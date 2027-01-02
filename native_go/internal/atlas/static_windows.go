//go:build windows && amd64 && singleexe && cgo

package atlas

/*
#include "../../native/standalone/atlas.h"
*/
import "C"
import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"
)

// generateSheet runs FreeType, Skia and the MTSDF packer in this process. No
// font files, charset files, images or child processes are created.
func generateSheet(ctx context.Context, sources []Source, opts Options) (*Result, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	ss, missing, e := selectSources(sources, opts.Keys)
	if e != nil {
		return nil, e
	}
	if len(ss) == 0 {
		return nil, fmt.Errorf("no prepared font can draw the requested glyphs")
	}
	threads := opts.Threads
	if threads < 0 {
		return nil, fmt.Errorf("atlas threads must not be negative")
	}
	if threads == 0 {
		threads = max(1, min(16, runtime.NumCPU()-2))
	}
	threads = min(threads, 64)
	state := C.hd_atlas_new()
	if state == nil {
		return nil, fmt.Errorf("cannot initialize FreeType")
	}
	defer C.hd_atlas_delete(state)
	cancelled := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { C.hd_atlas_cancel(state); close(cancelled) })
	defer func() {
		if !stop() {
			<-cancelled
		}
	}()
	report := Report{Sources: []SourceReport{}, DefaultGlyphCharacters: []string{}, Threads: threads}
	expected := map[rune]bool{}
	var msg [256]C.char
	for _, source := range ss {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		d := source.Data
		if len(d) == 0 {
			d, e = os.ReadFile(source.FontPath)
			if e != nil {
				return nil, e
			}
		}
		if len(d) == 0 || len(d) > math.MaxInt32 {
			return nil, fmt.Errorf("unsupported font size")
		}
		cs := source.Charset
		if C.hd_atlas_add(state, (*C.uchar)(unsafe.Pointer(&d[0])), C.int(len(d)), (*C.int32_t)(unsafe.Pointer(&cs[0])), C.int(len(cs)), &msg[0]) != 0 {
			return nil, fmt.Errorf("prepare atlas: %s", C.GoString(&msg[0]))
		}
		name := source.Name
		if name == "" {
			name = filepath.Base(source.FontPath)
		}
		report.Sources = append(report.Sources, SourceReport{name, len(cs), source.Custom})
		for _, ch := range cs {
			expected[ch] = true
		}
	}
	for _, cp := range missing {
		report.DefaultGlyphCharacters = append(report.DefaultGlyphCharacters, fmt.Sprintf("U+%04X", cp))
	}
	if opts.Progress != nil {
		opts.Progress(fmt.Sprintf("Generating atlas: %d glyphs / %d threads", len(expected), threads))
	}
	return fitSheet(func(w, h int) (*Result, error) {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		var out C.hd_sheet
		if C.hd_atlas_render(state, C.int(w), C.int(h), C.int(threads), &out, &msg[0]) != 0 {
			if e := ctx.Err(); e != nil {
				return nil, e
			}
			return nil, fmt.Errorf("atlas generation: %s", C.GoString(&msg[0]))
		}
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		w, h = int(out.w), int(out.h)
		if _, e := mipByteCount(w, h); e != nil {
			return nil, e
		}
		img := &image.NRGBA{Pix: C.GoBytes(unsafe.Pointer(out.pixels), C.int(w*h*4)), Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
		result := &Result{Image: img, Pixels: img.Pix, Glyphs: make(map[rune]Glyph, int(out.ng)), Report: report}
		var glyphList []Glyph
		for _, g := range unsafe.Slice(out.glyphs, int(out.ng)) {
			bound := func(v [4]C.double) *Bounds {
				if v == [4]C.double{} {
					return nil
				}
				return &Bounds{float64(v[0]), float64(v[1]), float64(v[2]), float64(v[3])}
			}
			x := Glyph{rune(g.code), float64(g.width), bound(g.atlas), bound(g.plane)}
			if _, e := Metrics(x); e != nil {
				return nil, e
			}
			result.Glyphs[x.Unicode] = x
			glyphList = append(glyphList, x)
		}
		for cp := range expected {
			if _, ok := result.Glyphs[cp]; !ok {
				return nil, fmt.Errorf("generator omitted supported glyph U+%04X", cp)
			}
		}
		if _, ok := result.Glyphs['?']; !ok {
			if _, ok = result.Glyphs[0x25a1]; !ok {
				return nil, fmt.Errorf("missing default '?' glyph")
			}
		}
		var pairs []kernJSON
		seen := map[[2]uint32]bool{}
		for _, k := range unsafe.Slice(out.kerns, int(out.nk)) {
			id := [2]uint32{uint32(k.left), uint32(k.right)}
			if seen[id] {
				continue
			}
			seen[id] = true
			result.Kerning = append(result.Kerning, Kerning{id[0], id[1], float64(k.advance)})
			pairs = append(pairs, kernJSON{id[0], id[1], float64(k.advance)})
		}
		if !opts.RawPixels {
			var buf bytes.Buffer
			if e := png.Encode(&buf, img); e != nil {
				return nil, e
			}
			result.PNG = buf.Bytes()
		}
		result.Metadata, e = json.Marshal(map[string]any{"atlas": map[string]any{"type": "mtsdf", "yOrigin": "top", "size": EmSize, "distanceRange": PixelRange, "width": w, "height": h}, "glyphs": glyphList, "kerning": pairs})
		return result, e
	}, opts)
}
