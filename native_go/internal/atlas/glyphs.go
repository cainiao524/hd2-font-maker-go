// Package atlas generates HD2 MTSDF atlases and patches their binary resources.
// Fonts must already be prepared by the caller; this package uses only the Go
// standard library and the native msdf-atlas-gen executable.
package atlas

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
)

const (
	EmSize          = 32
	PixelRange      = 8
	GlyphHeaderSize = 88
	// MaxAtlasWidth is the widest baked texture the game renders correctly.
	// Wider sheets put glyphs on the right edge, which the game draws inverted.
	MaxAtlasWidth = 2048
	// GlyphPadding is the gap between baked glyphs. The original Latin sheet
	// uses 2 px; a zero gap leaves white dots in the mip chain.
	GlyphPadding = 2
	// OuterPadding keeps every glyph off the texture border.
	OuterPadding = 1
)

// Bounds uses the generator's top-origin coordinates.
type Bounds struct {
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
}

type Glyph struct {
	Unicode     rune    `json:"unicode"`
	Advance     float64 `json:"advance"`
	AtlasBounds *Bounds `json:"atlasBounds,omitempty"`
	PlaneBounds *Bounds `json:"planeBounds,omitempty"`
}

// Metrics returns x, y, width, height, offsetX, offsetY, and advance in pixels.
func Metrics(g Glyph) ([7]float64, error) {
	m := [7]float64{0, 0, 0, 0, 0, 0, g.Advance * EmSize}
	if g.AtlasBounds != nil {
		if g.PlaneBounds == nil {
			return m, fmt.Errorf("glyph U+%04X has atlas bounds without plane bounds", g.Unicode)
		}
		a, p := g.AtlasBounds, g.PlaneBounds
		// HD2 includes another distance range above the baseline in this offset.
		m = [7]float64{a.Left, a.Top, a.Right - a.Left, a.Bottom - a.Top,
			p.Left * EmSize, p.Top*EmSize - PixelRange, g.Advance * EmSize}
	}
	for _, v := range m {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > math.MaxFloat32 {
			return m, fmt.Errorf("invalid metrics for glyph U+%04X", g.Unicode)
		}
	}
	return m, nil
}

// GlyphKeys validates the packed key/metric/kerning layout, preserving key order.
// Keys are uint32 so engine sentinels survive without Unicode conversions.
func GlyphKeys(payload []byte) ([]uint32, error) {
	if len(payload) < GlyphHeaderSize {
		return nil, fmt.Errorf("glyph table is shorter than its 88-byte header")
	}
	count := uint64(binary.LittleEndian.Uint32(payload[68:]))
	offset := uint64(binary.LittleEndian.Uint32(payload[72:]))
	kerns := uint64(binary.LittleEndian.Uint32(payload[76:]))
	koffset := uint64(binary.LittleEndian.Uint32(payload[80:]))
	if offset != GlyphHeaderSize || koffset != GlyphHeaderSize+32*count || uint64(len(payload)) != koffset+12*kerns {
		return nil, fmt.Errorf("unsupported baked glyph table layout")
	}
	keys := make([]uint32, int(count))
	for i := range keys {
		keys[i] = binary.LittleEndian.Uint32(payload[GlyphHeaderSize+4*i:])
	}
	return keys, nil
}

// Kerning is one pair emitted by msdf-atlas-gen. Advance is in ems, the same
// unit as Glyph.Advance. The baked record stores that advance in pixels.
type Kerning struct {
	Left, Right uint32
	Advance     float64
}

// ReplaceGlyphTable merges extra keys, rescales the original line metrics, and
// writes sorted keys and 28-byte metrics with no kerning. A key with no new
// glyph is left out, so the game falls back for it instead of drawing '?'; a
// key the original table stored with no ink (a space or control) keeps its
// advance. U+25A1, otherwise '?', is the header's default glyph.
func ReplaceGlyphTable(original []byte, width, height int, glyphs map[rune]Glyph, extraKeys ...uint32) ([]byte, error) {
	return ReplaceGlyphTableWithKerning(original, width, height, glyphs, nil, extraKeys...)
}

// ReplaceMatchingGlyphTable rewrites glyph records but keeps the original
// header: em size, line height, baseline, pixel range and the default '?'
// glyph. It updates 1/width and 1/height to the new sheet.
func ReplaceMatchingGlyphTable(original []byte, width, height int, glyphs map[rune]Glyph, kerns []Kerning, extraKeys ...uint32) ([]byte, error) {
	out, err := ReplaceGlyphTableWithKerning(original, width, height, glyphs, kerns, extraKeys...)
	if err != nil {
		return nil, err
	}
	recipW, recipH := readFloat(out, 20), readFloat(out, 24)
	if len(original) < GlyphHeaderSize || len(out) < GlyphHeaderSize {
		return nil, fmt.Errorf("glyph table header is incomplete")
	}
	copy(out[:68], original[:68])
	putFloat(out, 20, recipW)
	putFloat(out, 24, recipH)
	followDefaultGlyph(original, out)
	return out, nil
}

// ReplaceGlyphTableWithKerning is ReplaceGlyphTable plus kerning pairs.
// Each baked pair is 12 bytes: uint32 left Unicode, uint32 right Unicode, and
// float32 pixel adjustment. That is the stride GlyphKeys already requires
// (count at byte 76, records immediately after the 32-byte glyph rows). The
// three fields follow the rest of this little-endian table and the generator's
// unicode1/unicode2/advance. No shipping atlas in this repo has a non-zero
// kerning section to compare against.
func ReplaceGlyphTableWithKerning(original []byte, width, height int, glyphs map[rune]Glyph, kerns []Kerning, extraKeys ...uint32) ([]byte, error) {
	keys, err := GlyphKeys(original)
	if err != nil {
		return nil, err
	}
	if _, err := mipByteCount(width, height); err != nil {
		return nil, err
	}
	def, ok := glyphs[0x25a1]
	if !ok {
		def, ok = glyphs['?']
	}
	if !ok {
		return nil, fmt.Errorf("missing default '?' glyph")
	}
	defaultMetrics, err := Metrics(def)
	if err != nil {
		return nil, err
	}
	oldSize, oldHeight, oldBase := readFloat(original, 8), readFloat(original, 12), readFloat(original, 16)
	if oldSize <= 0 || math.IsNaN(oldSize) || math.IsInf(oldSize, 0) {
		return nil, fmt.Errorf("invalid original glyph size")
	}
	ratio := EmSize / oldSize
	blank := blankRows(original, keys, ratio)
	keys = append(keys, extraKeys...)
	slices.Sort(keys)
	keys = slices.Compact(keys)
	keys = slices.DeleteFunc(keys, func(cp uint32) bool {
		_, kept := blank[cp]
		return !kept && !hasGlyph(glyphs, cp)
	})
	if uint64(len(keys)) > (math.MaxUint32-GlyphHeaderSize)/32 {
		return nil, fmt.Errorf("glyph table is too large")
	}
	present := make(map[uint32]bool, len(keys))
	for _, cp := range keys {
		present[cp] = true
	}
	written := bakeKerning(kerns, present)
	kernStart := GlyphHeaderSize + 32*len(keys)
	if uint64(len(written)) > (math.MaxUint32-uint64(kernStart))/12 {
		return nil, fmt.Errorf("kerning table is too large")
	}
	out := make([]byte, kernStart+12*len(written))
	copy(out, original[:GlyphHeaderSize])
	for i, v := range []float64{EmSize, oldHeight * ratio, oldBase * ratio, 1 / float64(width), 1 / float64(height)} {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > math.MaxFloat32 {
			return nil, fmt.Errorf("invalid original line metrics")
		}
		putFloat(out, 8+4*i, v)
	}
	putFloat(out, 36, PixelRange)
	putMetrics(out, 40, defaultMetrics)
	for i, v := range []uint32{uint32(len(keys)), GlyphHeaderSize, uint32(len(written)), uint32(kernStart), 0} {
		binary.LittleEndian.PutUint32(out[68+4*i:], v)
	}
	for i, cp := range keys {
		binary.LittleEndian.PutUint32(out[GlyphHeaderSize+4*i:], cp)
		m := blank[cp]
		if hasGlyph(glyphs, cp) {
			m, err = Metrics(glyphs[rune(cp)])
			if err != nil {
				return nil, err
			}
		}
		putMetrics(out, GlyphHeaderSize+4*len(keys)+28*i, m)
	}
	for i, pair := range written {
		off := kernStart + 12*i
		binary.LittleEndian.PutUint32(out[off:], pair.Left)
		binary.LittleEndian.PutUint32(out[off+4:], pair.Right)
		putFloat(out, off+8, pair.Advance*EmSize)
	}
	return out, nil
}

type bakedKern struct {
	Left, Right uint32
	Advance     float64
}

// bakeKerning keeps the first pair for each ordered couple, drops pairs whose
// characters are not in the baked key set, and sorts by left then right.
func bakeKerning(kerns []Kerning, present map[uint32]bool) []bakedKern {
	type key struct{ left, right uint32 }
	chosen := make(map[key]float64)
	var order []key
	for _, pair := range kerns {
		if !present[pair.Left] || !present[pair.Right] {
			continue
		}
		adv := pair.Advance * EmSize
		if math.IsNaN(adv) || math.IsInf(adv, 0) || adv == 0 || math.Abs(adv) > math.MaxFloat32 {
			continue
		}
		id := key{pair.Left, pair.Right}
		if _, ok := chosen[id]; ok {
			continue
		}
		chosen[id] = pair.Advance
		order = append(order, id)
	}
	slices.SortFunc(order, func(a, b key) int {
		return cmp.Or(cmp.Compare(a.left, b.left), cmp.Compare(a.right, b.right))
	})
	out := make([]bakedKern, len(order))
	for i, id := range order {
		out[i] = bakedKern{id.left, id.right, chosen[id]}
	}
	return out
}

func hasGlyph(glyphs map[rune]Glyph, cp uint32) bool {
	if cp > math.MaxInt32 {
		return false
	}
	_, ok := glyphs[rune(cp)]
	return ok
}

// blankRows returns the original rows that draw nothing (zero-size atlas
// bounds), as advance-only metrics rescaled to the new em size.
func blankRows(original []byte, keys []uint32, ratio float64) map[uint32][7]float64 {
	out := map[uint32][7]float64{}
	base := GlyphHeaderSize + 4*len(keys)
	for i, cp := range keys {
		off := base + 28*i
		if off+28 > len(original) {
			break
		}
		if readFloat(original, off+8) != 0 || readFloat(original, off+12) != 0 {
			continue
		}
		out[cp] = [7]float64{6: readFloat(original, off+24) * ratio}
	}
	return out
}

func readFloat(b []byte, offset int) float64 {
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(b[offset:])))
}
func putFloat(b []byte, offset int, value float64) {
	binary.LittleEndian.PutUint32(b[offset:], math.Float32bits(float32(value)))
}
func putMetrics(b []byte, offset int, values [7]float64) {
	for i, v := range values {
		putFloat(b, offset+4*i, v)
	}
}
