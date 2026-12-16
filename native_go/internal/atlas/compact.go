package atlas

import (
	"fmt"
	"image"
	"math"
	"slices"
	"sort"
)

// maxCrop is how much empty field compact takes off each side of a glyph. The
// generator leaves 2 px more than the range needs; the game's own sheets do not.
const maxCrop = 2

// compact repacks a sheet in rows across width. The generator is asked for
// growing heights, each half as tall again as the last, so a sheet can end up a
// third empty; uncompressed, that is tens of megabytes of video memory. Empty
// rows and columns around each glyph go too. A sheet that is still taller than
// maxHeight leaves out optional characters, the last ones first.
func compact(result *Result, width, maxHeight int, optional []rune) (*Result, error) {
	type item struct {
		cp  rune
		src image.Rectangle
	}
	var items []item
	glyphs := make(map[rune]Glyph, len(result.Glyphs))
	for cp, g := range result.Glyphs {
		glyphs[cp] = g
		if b := g.AtlasBounds; b != nil {
			box := image.Rect(int(math.Floor(b.Left)), int(math.Floor(b.Top)), int(math.Ceil(b.Right)), int(math.Ceil(b.Bottom)))
			cropped := cropEmpty(result.Image, box)
			if cropped != box && g.PlaneBounds != nil {
				left, top := float64(cropped.Min.X-box.Min.X), float64(cropped.Min.Y-box.Min.Y)
				right, bottom := float64(box.Max.X-cropped.Max.X), float64(box.Max.Y-cropped.Max.Y)
				p := *g.PlaneBounds
				g.AtlasBounds = &Bounds{Left: b.Left + left, Top: b.Top + top, Right: b.Right - right, Bottom: b.Bottom - bottom}
				g.PlaneBounds = &Bounds{Left: p.Left + left/EmSize, Top: p.Top + top/EmSize, Right: p.Right - right/EmSize, Bottom: p.Bottom - bottom/EmSize}
				glyphs[cp], box = g, cropped
			}
			items = append(items, item{cp, box})
		}
	}
	slices.SortFunc(items, func(a, b item) int {
		if a.src.Dy() != b.src.Dy() {
			return b.src.Dy() - a.src.Dy()
		}
		if a.src.Dx() != b.src.Dx() {
			return b.src.Dx() - a.src.Dx()
		}
		return int(a.cp - b.cp)
	})
	widest := 0
	for _, g := range items {
		widest = max(widest, g.src.Dx()+2*OuterPadding)
	}
	if widest > width {
		return nil, fmt.Errorf("a %d px wide glyph does not fit the %d px sheet", widest-2*OuterPadding, width)
	}
	order := make(map[rune]int, len(optional)) // 0 is required
	for i, cp := range optional {
		if cp != '?' && cp != 0x25A1 {
			order[cp] = i + 1
		}
	}
	// layout places the glyphs up to a place in the optional list.
	layout := func(last int) ([]item, []image.Point, int) {
		kept := slices.DeleteFunc(slices.Clone(items), func(g item) bool { return order[g.cp] > last })
		at := make([]image.Point, len(kept))
		x, y, row := OuterPadding, OuterPadding, 0
		for i, g := range kept {
			if x+g.src.Dx()+OuterPadding > width {
				x, y, row = OuterPadding, y+row+GlyphPadding, 0
			}
			at[i] = image.Pt(x, y)
			x += g.src.Dx() + GlyphPadding
			row = max(row, g.src.Dy())
		}
		return kept, at, (y + row + OuterPadding + 63) &^ 63
	}
	last := sort.Search(len(optional)+1, func(n int) bool {
		_, _, height := layout(n)
		return height > maxHeight
	}) - 1
	if last < 0 {
		return nil, ErrOverBudget
	}
	kept, at, height := layout(last)
	for cp, n := range order {
		if n > last {
			delete(glyphs, cp)
		}
	}
	sheet := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i, it := range kept {
		copyBox(sheet, at[i], result.Image, it.src)
		greyEdge(sheet, image.Rectangle{Min: at[i], Max: at[i].Add(it.src.Size())})
		g := glyphs[it.cp]
		dx, dy := float64(at[i].X-it.src.Min.X), float64(at[i].Y-it.src.Min.Y)
		g.AtlasBounds = &Bounds{Left: g.AtlasBounds.Left + dx, Top: g.AtlasBounds.Top + dy, Right: g.AtlasBounds.Right + dx, Bottom: g.AtlasBounds.Bottom + dy}
		glyphs[it.cp] = g
	}
	out := *result
	out.PNG, out.Metadata = nil, nil
	out.Report.TrimmedToOriginal = len(result.Glyphs) - len(glyphs)
	out.Image, out.Pixels, out.Glyphs = sheet, sheet.Pix, glyphs
	return &out, nil
}

// cropEmpty takes up to maxCrop rows and columns off each side of box while
// the two outermost ones are farther from the outline than the field reaches.
func cropEmpty(img *image.NRGBA, box image.Rectangle) image.Rectangle {
	empty := func(r image.Rectangle) bool {
		r = r.Intersect(img.Rect)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if img.Pix[img.PixOffset(x, y)+3] != 0 {
					return false
				}
			}
		}
		return true
	}
	for _, side := range []struct {
		edge func(image.Rectangle) image.Rectangle
		cut  func(*image.Rectangle)
	}{
		{func(r image.Rectangle) image.Rectangle { return image.Rect(r.Min.X, r.Min.Y, r.Min.X+2, r.Max.Y) }, func(r *image.Rectangle) { r.Min.X++ }},
		{func(r image.Rectangle) image.Rectangle { return image.Rect(r.Max.X-2, r.Min.Y, r.Max.X, r.Max.Y) }, func(r *image.Rectangle) { r.Max.X-- }},
		{func(r image.Rectangle) image.Rectangle { return image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+2) }, func(r *image.Rectangle) { r.Min.Y++ }},
		{func(r image.Rectangle) image.Rectangle { return image.Rect(r.Min.X, r.Max.Y-2, r.Max.X, r.Max.Y) }, func(r *image.Rectangle) { r.Max.Y-- }},
	} {
		for range maxCrop {
			if box.Dx() <= 4 || box.Dy() <= 4 || !empty(side.edge(box)) {
				break
			}
			side.cut(&box)
		}
	}
	return box
}
