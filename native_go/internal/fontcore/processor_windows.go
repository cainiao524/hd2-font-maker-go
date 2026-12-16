//go:build windows && amd64

package fontcore

import (
	"context"
	"encoding/binary"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"

	"hd2font/native/internal/geometry"
	"hd2font/native/internal/harfbuzz"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

type memoEntry struct {
	done chan struct{}
	data []byte
	err  error
}
type Processor struct {
	Geometry *geometry.Engine
	HB       *harfbuzz.Engine
	Workers  int
	mu       sync.Mutex
	memo     map[string]*memoEntry
}

func NewProcessor(binDir string, workers int) (*Processor, error) {
	g, err := geometry.Open(binDir)
	if err != nil {
		return nil, err
	}
	hb, err := harfbuzz.Open(binDir)
	if err != nil {
		g.Close()
		return nil, err
	}
	if workers <= 0 {
		workers = min(12, runtime.NumCPU())
	}
	return &Processor{Geometry: g, HB: hb, Workers: workers, memo: map[string]*memoEntry{}}, nil
}
func (p *Processor) Close() error {
	e := p.HB.Close()
	g := p.Geometry.Close()
	p.memo = nil
	if e != nil {
		return e
	}
	return g
}
func (p *Processor) shared(ctx context.Context, key string, work func() ([]byte, error)) ([]byte, error) {
	p.mu.Lock()
	e := p.memo[key]
	if e != nil {
		p.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-e.done:
			return e.data, e.err
		}
	}
	e = &memoEntry{done: make(chan struct{})}
	p.memo[key] = e
	p.mu.Unlock()
	e.data, e.err = work()
	p.mu.Lock()
	if e.err != nil {
		delete(p.memo, key)
	}
	close(e.done)
	p.mu.Unlock()
	return e.data, e.err
}
func glyphJobs(ctx context.Context, n, workers int, job func(int) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var once sync.Once
	var first error
	jobs := make(chan int)
	for w := 0; w < min(n, max(1, workers)); w++ {
		wg.Go(func() {
			for id := range jobs {
				if ctx.Err() != nil {
					return
				}
				if err := job(id); err != nil {
					once.Do(func() { first = fmt.Errorf("glyph %d: %w", id, err); cancel() })
					return
				}
			}
		})
	}
feed:
	for i := 0; i < n; i++ {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	if first != nil {
		return first
	}
	return ctx.Err()
}
func canonicalFont(data []byte, index int) (*sfntio.Font, []byte, error) {
	f, err := sfntio.Parse(data, index)
	if err != nil {
		return nil, nil, err
	}
	raw, err := f.Bytes()
	if err != nil {
		return nil, nil, err
	}
	face, err := inventory.InspectFace(raw)
	if err != nil {
		return nil, nil, err
	}
	f.Tables["cmap"] = sfntio.UnicodeCmap(face.Cmap)
	delete(f.Tables, "DSIG")
	raw, err = f.Bytes()
	return f, raw, err
}

func (p *Processor) Prepare(ctx context.Context, data []byte, index uint32, axes map[string]float32, outlines bool) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, raw, err := canonicalFont(data, int(index))
	if err != nil {
		return nil, err
	}
	if f.Tables["fvar"] != nil || f.Tables["CFF2"] != nil {
		raw, err = p.HB.Instance(raw, 0, axes)
		if err != nil {
			return nil, err
		}
		f, raw, err = canonicalFont(raw, 0)
		if err != nil {
			return nil, err
		}
	} else if len(axes) > 0 {
		return nil, fmt.Errorf("static font has no variable axes")
	}
	m, err := fontMetrics(f)
	if err != nil {
		return nil, err
	}
	if outlines {
		raw, err = p.transform(ctx, raw, transformOptions{ttf: m.ttf, upm: m.upm, simplify: true, clean: m.upm >= 1000, fractional: !m.ttf})
		if err != nil {
			return nil, err
		}
	}
	if m.upm < 1000 {
		raw, err = p.transform(ctx, raw, transformOptions{ttf: m.ttf, upm: 1024, clean: outlines})
		if err != nil {
			return nil, err
		}
	}
	return raw, nil
}

// anyGlyph reports whether match holds for the outline of any glyph.
func (p *Processor) anyGlyph(f *sfntio.Font, m *metrics, raw []byte, match func(geometry.Path) bool) bool {
	var face *harfbuzz.Face
	if !m.ttf {
		var err error
		if face, err = p.HB.NewFace(raw, 0); err != nil {
			return false
		}
		defer face.Close()
	}
	for id := range m.count {
		var path geometry.Path
		var err error
		if m.ttf {
			path, err = glyphPath(f, m, uint16(id))
		} else {
			path, err = face.Draw(uint32(id), 0)
		}
		if err == nil && match(path) {
			return true
		}
	}
	return false
}

func (p *Processor) Style(ctx context.Context, data []byte, weight int, pixelGrid, outlines bool) ([]byte, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if weight == 400 {
		return data, 0, nil
	}
	f, err := sfntio.Parse(data, 0)
	if err != nil {
		return nil, 0, err
	}
	m, err := fontMetrics(f)
	if err != nil {
		return nil, 0, err
	}
	radius := inventory.EmphasisRadius(float64(m.upm), weight, pixelGrid)
	if radius == 0 {
		return data, 0, nil
	}
	if radius < 0 {
		own, err := p.measure(data)
		if err != nil {
			return nil, 0, err
		}
		if own.stroke > 0 && own.stroke < hairline {
			return data, 0, nil // thinner would only blur
		}
	}
	var fallbacks atomic.Int32
	result, err := p.transform(ctx, data, transformOptions{ttf: m.ttf, upm: m.upm, radius: float32(radius), pixel: pixelGrid, clean: outlines, fallbacks: &fallbacks})
	if err != nil {
		return nil, int(fallbacks.Load()), err
	}
	f, err = sfntio.Parse(result, 0)
	if err != nil {
		return nil, int(fallbacks.Load()), err
	}
	if len(f.Tables["OS/2"]) >= 6 {
		recorded := weight
		if recorded < 1 {
			recorded = 1
		} else if recorded > 1000 {
			recorded = 1000
		}
		binary.BigEndian.PutUint16(f.Tables["OS/2"][4:], uint16(recorded))
	}
	out, err := f.Bytes()
	return out, int(fallbacks.Load()), err
}

// PrepareAtlasFallback follows atlas.py's original-font path. A donor keeps
// its own UPM: scaling a small donor to the custom font's grid would introduce
// a quantization step absent from 1.3's independent FreeType atlas sources.
func (p *Processor) PrepareAtlasFallback(ctx context.Context, data []byte, outlines bool) ([]byte, error) {
	if !outlines {
		return data, ctx.Err()
	}
	f, raw, err := canonicalFont(data, 0)
	if err != nil {
		return nil, err
	}
	m, err := fontMetrics(f)
	if err != nil {
		return nil, err
	}
	return p.transform(ctx, raw, transformOptions{ttf: m.ttf, upm: m.upm, simplify: true, clean: true, fractional: !m.ttf})
}

func (p *Processor) Conform(ctx context.Context, data []byte, targetTTF bool, targetUPM uint16, layout []byte, outlines bool) ([]byte, [3]float32, error) {
	var metrics [3]float32
	if outlines {
		key := "v13-normalize:" + inventory.Digest(data)
		var err error
		data, err = p.shared(ctx, key, func() ([]byte, error) {
			f, err := sfntio.Parse(data, 0)
			if err != nil {
				return nil, err
			}
			m, err := fontMetrics(f)
			if err != nil {
				return nil, err
			}
			return p.transform(ctx, data, transformOptions{ttf: m.ttf, upm: m.upm, simplify: true})
		})
		if err != nil {
			return nil, metrics, err
		}
	}
	raw, err := p.transform(ctx, data, transformOptions{ttf: targetTTF, upm: targetUPM, clean: outlines})
	if err != nil {
		return nil, metrics, err
	}
	f, err := sfntio.Parse(raw, 0)
	if err != nil {
		return nil, metrics, err
	}
	m, err := fontMetrics(f)
	if err != nil {
		return nil, metrics, err
	}
	if p.anyGlyph(f, m, raw, func(path geometry.Path) bool { return onGrid(path, m.upm) }) {
		raw, err = p.transform(ctx, raw, transformOptions{ttf: m.ttf, upm: m.upm, nudge: true})
		if err != nil {
			return nil, metrics, err
		}
		if f, err = sfntio.Parse(raw, 0); err != nil {
			return nil, metrics, err
		}
	}
	if len(layout) > 0 {
		base, err := sfntio.Parse(layout, 0)
		if err != nil {
			return nil, metrics, err
		}
		if len(base.Tables["head"]) < 20 {
			return nil, metrics, fmt.Errorf("layout font header")
		}
		r := float64(targetUPM) / float64(binary.BigEndian.Uint16(base.Tables["head"][18:]))
		for tag, offsets := range map[string][]int{"hhea": {4, 6, 8}, "OS/2": {68, 70, 72}} {
			for _, o := range offsets {
				if len(f.Tables[tag]) >= o+2 && len(base.Tables[tag]) >= o+2 {
					v := int(int16(binary.BigEndian.Uint16(base.Tables[tag][o:])))
					binary.BigEndian.PutUint16(f.Tables[tag][o:], uint16(scaledInt(v, r)))
				}
			}
		}
	}
	h := f.Tables["hhea"]
	asc, desc, gap := int16(binary.BigEndian.Uint16(h[4:])), int16(binary.BigEndian.Uint16(h[6:])), int16(binary.BigEndian.Uint16(h[8:]))
	metrics = [3]float32{float32(asc), float32(desc), float32(int(asc) - int(desc) + int(gap))}
	raw, err = f.Bytes()
	return raw, metrics, err
}

// Fit describes what FitToGame changed, 1 or 0 meaning nothing.
type Fit struct{ Letters, Hanzi float64 }

// FitToGame resizes a font that fills its em to the game font it replaces, so
// that it stays inside the key caps, counters and lines laid out for that font.
// Letters, digits and half-width punctuation take the height of the game's
// capitals. Hanzi and kana take the height and position of the game's hanzi
// and keep their advance. A font of ordinary proportions comes back unchanged.
func (p *Processor) FitToGame(ctx context.Context, data, original []byte) ([]byte, Fit, error) {
	none := Fit{1, 1}
	own, err := p.measure(data)
	if err != nil {
		return nil, none, err
	}
	game, err := p.measure(original)
	if err != nil {
		return nil, none, err
	}
	var letters, cells glyphFit
	if own.cap > oversizedCap && game.cap > 0 && game.cap < own.cap {
		letters.ratio = game.cap / own.cap
	}
	if own.hasBody {
		body := gameBody
		if game.hasBody {
			body = game.body
		}
		cells = fitBody(own.body, body, own.stroke, own.metrics.upm)
	}
	if letters == (glyphFit{}) && cells == (glyphFit{}) {
		return data, none, nil
	}
	out, err := p.transform(ctx, data, transformOptions{ttf: own.metrics.ttf, upm: own.metrics.upm, fit: fitGlyphs(own.cmap, own.metrics, letters, cells)})
	fit := none
	if letters.ratio > 0 {
		fit.Letters = letters.ratio
	}
	if cells.ratio > 0 {
		fit.Hanzi = cells.ratio
	}
	return out, fit, err
}

type proportions struct {
	metrics *metrics
	cmap    map[rune]uint16
	cap     float64    // height of H over the baseline in ems, 0 without an H
	body    [2]float64 // average bottom and top of hanzi in ems
	hasBody bool
	stroke  float64 // hanzi stroke width in ems, 0 when unknown
}

func (p *Processor) measure(data []byte) (*proportions, error) {
	f, err := sfntio.Parse(data, 0)
	if err != nil {
		return nil, err
	}
	m, err := fontMetrics(f)
	if err != nil {
		return nil, err
	}
	face, err := inventory.InspectFace(data)
	if err != nil {
		return nil, err
	}
	hb, err := p.HB.NewFace(data, 0)
	if err != nil {
		return nil, err
	}
	defer hb.Close()
	out := &proportions{metrics: m, cmap: face.Cmap}
	draw := func(cp rune) (geometry.Path, error) {
		gid, ok := face.Cmap[cp]
		if !ok {
			return nil, nil
		}
		return hb.Draw(uint32(gid), 0)
	}
	ink := func(cp rune) ([4]float64, bool, error) {
		path, err := draw(cp)
		if err != nil {
			return [4]float64{}, false, err
		}
		box, ok := pathBox(path)
		return box, ok, nil
	}
	upm := float64(m.upm)
	if box, ok, err := ink('H'); err != nil {
		return nil, err
	} else if ok {
		out.cap = box[3] / upm
	}
	drawn, wanted := 0, 0
	for _, cp := range bodySample {
		wanted++
		box, ok, err := ink(cp)
		if err != nil {
			return nil, err
		}
		if ok {
			drawn++
			out.body[0] += box[1] / upm
			out.body[1] += box[3] / upm
		}
	}
	var area, length float64
	for _, cp := range strokeSample {
		path, err := draw(cp)
		if err != nil {
			return nil, err
		}
		area, length = area+geometry.AbsArea(path), length+perimeter(path)
	}
	if length > 0 {
		out.stroke = 2 * area / length / upm
	}
	if out.hasBody = drawn*2 >= wanted; out.hasBody {
		out.body[0] /= float64(drawn)
		out.body[1] /= float64(drawn)
	}
	return out, nil
}
