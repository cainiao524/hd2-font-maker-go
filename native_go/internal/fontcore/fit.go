package fontcore

import (
	"math"
	"slices"

	"hd2font/native/internal/geometry"
)

const (
	// oversizedCap is the capital height, in ems, past which a font's letters
	// are drawn for another size than the game's. Text faces run from .62 to
	// .76; a pixel font that fills its em reaches .875.
	oversizedCap = .8
	// oversizedBody is the average hanzi height, in ems, past which the hanzi
	// nearly touch those of the next line. The game's run from .86 to .93 and
	// ordinary text faces to .945.
	oversizedBody = .96
	// hairline is the hanzi stroke, in ems, under which a thinner one no longer
	// fills a screen pixel at interface sizes and turns grey and blurred. The
	// game's text weights run from .073 to .080.
	hairline = .065
	// fullwidth is the advance, in ems, from which a glyph is a whole CJK cell
	// and is not resized along with the letters.
	fullwidth = .95
)

// glyphFit is how one glyph is resized. The zero value means not at all.
type glyphFit struct {
	ratio float64
	// cell keeps the advance and resizes about the middle of it, as an
	// ideograph must stay centred in its cell. Other glyphs scale as a whole.
	cell bool
	rise float64 // added to y after scaling, in font units
	// expand is the outline offset, in font units, that gives a thin stroke
	// back the width it lost to scaling.
	expand float64
}

func (g glyphFit) x(x float64, advance uint16) float64 {
	if g.cell {
		middle := float64(advance) / 2
		return middle + (x-middle)*g.ratio
	}
	return x * g.ratio
}

func (g glyphFit) advance(advance uint16) uint16 {
	if g.cell {
		return advance
	}
	return uint16(math.Round(float64(advance) * g.ratio))
}

func (g glyphFit) path(path geometry.Path, advance uint16) geometry.Path {
	out := slices.Clone(path)
	eachPoint(out, func(x, y *float32) {
		*x = float32(g.x(float64(*x), advance))
		*y = float32(float64(*y)*g.ratio + g.rise)
	})
	return out
}

// isCell reports whether a character is drawn like an ideograph: hanzi, kana
// and the punctuation and full-width forms that go with them. Hangul is drawn
// on a smaller body of its own.
func isCell(cp rune) bool {
	switch {
	case cp >= 0x3130 && cp <= 0x318F, cp >= 0x3200 && cp <= 0x321E, cp >= 0xFFA0 && cp <= 0xFFDC:
		return false
	}
	return cp >= 0x2E80 && cp <= 0x9FFF || cp >= 0xF900 && cp <= 0xFAFF ||
		cp >= 0xFE10 && cp <= 0xFE4F || cp >= 0xFF00 && cp <= 0xFFEF || cp >= 0x20000 && cp <= 0x3FFFF
}

// fitGlyphs gives every glyph its resizing: letters, digits and half-width
// punctuation, which is everything before the CJK blocks that is not a full
// cell wide, and cells. A glyph of both, or of neither, is left alone, unless
// a letter shares it with a cell: then it is a cell.
func fitGlyphs(cmap map[rune]uint16, m *metrics, letters, cells glyphFit) []glyphFit {
	out := make([]glyphFit, m.count)
	limit := fullwidth * float64(m.upm)
	for cp, gid := range cmap {
		if cp < 0x2E80 && int(gid) < m.count && float64(m.advances[gid]) < limit {
			out[gid] = letters
		}
	}
	for cp, gid := range cmap {
		if cp >= 0x2E80 && cp != 0xFEFF && !isCell(cp) && int(gid) < m.count {
			out[gid] = glyphFit{}
		}
	}
	for cp, gid := range cmap {
		if isCell(cp) && int(gid) < m.count {
			out[gid] = cells
		}
	}
	return out
}

// bodySample is common interface hanzi, all present in both the game's
// Chinese and Japanese fonts, whose ink is averaged to measure a font's body.
const bodySample = "回合得分地火彈油三告效果社交採購指令河道選擇設定任務報重機量大小前上下中文字音高低最新使用目標"

// strokeSample has only straight, separate strokes in any design.
const strokeSample = "回中上下目"

// SizeSample is every character FitToGame measures. A subset without them
// comes back at its own size.
const SizeSample = "H" + bodySample + strokeSample

// perimeter is the length of an outline, its curves taken through their
// control points.
func perimeter(path geometry.Path) float64 {
	var total float64
	var start, at [2]float64
	to := func(p [2]float64) { total, at = total+math.Hypot(p[0]-at[0], p[1]-at[1]), p }
	for _, c := range path {
		point := func(i int) [2]float64 { return [2]float64{float64(c.Points[i]), float64(c.Points[i+1])} }
		switch c.Verb {
		case geometry.Move:
			start, at = point(0), point(0)
		case geometry.Line:
			to(point(0))
		case geometry.Quad:
			to(point(0))
			to(point(2))
		case geometry.Cubic:
			to(point(0))
			to(point(2))
			to(point(4))
		case geometry.Close:
			to(start)
		}
	}
	return total
}

// gameBody is the average body of the game's Chinese fonts, for a game font
// without hanzi: the Latin ones still draw the player names of an imported font.
var gameBody = [2]float64{-.07, .82}

// fitBody maps the hanzi body own, bottom and top in ems, onto the game's. A
// hairline stroke keeps its width.
func fitBody(own, game [2]float64, stroke float64, upm uint16) glyphFit {
	height := own[1] - own[0]
	if height <= oversizedBody || game[1]-game[0] >= height {
		return glyphFit{}
	}
	ratio := (game[1] - game[0]) / height
	fit := glyphFit{ratio: ratio, cell: true, rise: math.Round((game[0] - own[0]*ratio) * float64(upm))}
	if stroke < hairline {
		fit.expand = stroke * (1 - ratio) / 2 * float64(upm)
	}
	return fit
}

// sampleGrid is the em size, in texels, of the distance fields the game makes
// from a runtime font.
const sampleGrid = 32

// offGrid is how far, in ems, a glyph is moved right and up when every side of
// its box lies on the sampling grid. The game then mistakes the corners it
// fills for the background and draws it inverted, as it did with E, F, H, K and
// L of a pixel font. None of the game's own glyphs sit like that. The move is a
// sixteenth of a texel, under a tenth of a screen pixel.
const offGrid = .002

func onGrid(path geometry.Path, upm uint16) bool {
	box, ok := pathBox(path)
	texel := float64(upm) / sampleGrid
	for _, v := range box {
		ok = ok && math.Abs(v-math.Round(v/texel)*texel) < offGrid/2*float64(upm)
	}
	return ok
}

// nudge moves a path by offGrid, at least one whole unit.
func nudge(path geometry.Path, upm uint16) geometry.Path {
	by := float32(max(1, math.Round(offGrid*float64(upm))))
	out := slices.Clone(path)
	eachPoint(out, func(x, y *float32) { *x, *y = *x+by, *y+by })
	return out
}
