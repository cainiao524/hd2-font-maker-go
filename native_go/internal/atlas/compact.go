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
	var boxes glyphBoxes
	boxes.add(result)
	return boxes.pack(*result, width, maxHeight, optional, false)
}

type packItem struct {
	cp    rune
	src   image.Rectangle
	sheet *image.NRGBA
	at    image.Point
}

type glyphBoxes struct {
	glyphs    map[rune]Glyph
	items     []packItem
	blockArea int
}

func alignBlock(n int) int { return (n + 3) &^ 3 }

// Each batch has its own canvas. Keep the first copy of the default glyph.
func (boxes *glyphBoxes) add(result *Result) {
	if boxes.glyphs == nil {
		boxes.glyphs = make(map[rune]Glyph, len(result.Glyphs))
	}
	for cp, g := range result.Glyphs {
		if _, seen := boxes.glyphs[cp]; seen {
			continue
		}
		if b := g.AtlasBounds; b != nil {
			box := image.Rect(int(math.Floor(b.Left)), int(math.Floor(b.Top)), int(math.Ceil(b.Right)), int(math.Ceil(b.Bottom)))
			cropped := cropEmpty(result.Image, box)
			if cropped != box && g.PlaneBounds != nil {
				left, top := float64(cropped.Min.X-box.Min.X), float64(cropped.Min.Y-box.Min.Y)
				right, bottom := float64(box.Max.X-cropped.Max.X), float64(box.Max.Y-cropped.Max.Y)
				p := *g.PlaneBounds
				g.AtlasBounds = &Bounds{Left: b.Left + left, Top: b.Top + top, Right: b.Right - right, Bottom: b.Bottom - bottom}
				g.PlaneBounds = &Bounds{Left: p.Left + left/EmSize, Top: p.Top + top/EmSize, Right: p.Right - right/EmSize, Bottom: p.Bottom - bottom/EmSize}
				box = cropped
			}
			boxes.items = append(boxes.items, packItem{cp: cp, src: box, sheet: result.Image})
			// Even a row with no wasted space needs a gap and a whole
			// number of blocks per box, including the leading margin.
			boxes.blockArea += alignBlock(box.Dx()+GlyphPadding) * alignBlock(box.Dy()+GlyphPadding)
		}
		boxes.glyphs[cp] = g
	}
}

func (boxes *glyphBoxes) pack(out Result, width, maxHeight int, optional []rune, bc7 bool) (*Result, error) {
	items, glyphs := boxes.items, boxes.glyphs
	slices.SortFunc(items, func(a, b packItem) int {
		if a.src.Dy() != b.src.Dy() {
			return b.src.Dy() - a.src.Dy()
		}
		if a.src.Dx() != b.src.Dx() {
			return b.src.Dx() - a.src.Dx()
		}
		return int(a.cp - b.cp)
	})
	width, height, last, err := packRows(items, width, maxHeight, optional, bc7)
	if err != nil {
		return nil, err
	}
	count := len(glyphs)
	for _, cp := range optional[last:] {
		if cp != '?' && cp != 0x25a1 {
			delete(glyphs, cp)
		}
	}
	sheet := image.NewNRGBA(image.Rect(0, 0, width, height))
	for _, it := range items {
		g, kept := glyphs[it.cp]
		if !kept {
			continue
		}
		copyBox(sheet, it.at, it.sheet, it.src)
		greyEdge(sheet, image.Rectangle{Min: it.at, Max: it.at.Add(it.src.Size())})
		dx, dy := float64(it.at.X-it.src.Min.X), float64(it.at.Y-it.src.Min.Y)
		g.AtlasBounds = &Bounds{Left: g.AtlasBounds.Left + dx, Top: g.AtlasBounds.Top + dy, Right: g.AtlasBounds.Right + dx, Bottom: g.AtlasBounds.Bottom + dy}
		glyphs[it.cp] = g
	}
	out.PNG, out.Metadata = nil, nil
	out.Report.TrimmedToOriginal = count - len(glyphs)
	out.Image, out.Pixels, out.Glyphs = sheet, sheet.Pix, glyphs
	return &out, nil
}

// Try every allowed width before discarding any optional characters.
// Aligning the next origin after the gap keeps level-zero blocks disjoint.
func packRows(items []packItem, width, maxHeight int, optional []rune, bc7 bool) (int, int, int, error) {
	align := func(n int) int { return n }
	if bc7 {
		align = alignBlock
	}
	margin := align(OuterPadding)
	order := make(map[rune]int, len(optional))
	for i, cp := range optional {
		if cp != '?' && cp != 0x25a1 {
			order[cp] = i + 1
		}
	}
	layout := func(last int) int {
		x, y, row := margin, margin, 0
		for i, g := range items {
			if order[g.cp] > last {
				continue
			}
			if margin+g.src.Dx()+OuterPadding > width {
				return maxHeight + 1
			}
			if x+g.src.Dx()+OuterPadding > width {
				x, y, row = margin, align(y+row+GlyphPadding), 0
			}
			items[i].at = image.Pt(x, y)
			x = align(x + g.src.Dx() + GlyphPadding)
			row = max(row, g.src.Dy())
		}
		return (y + row + OuterPadding + 63) &^ 63
	}
	if bc7 {
		widths := []int{width, 4096, 8192}
		slices.Sort(widths)
		for _, w := range slices.Compact(widths) {
			width, maxHeight = w, maxBC7Height
			if height := layout(len(optional)); height <= maxHeight {
				return width, height, len(optional), nil
			}
		}
	} else {
		widest := 0
		for _, g := range items {
			widest = max(widest, g.src.Dx()+2*OuterPadding)
		}
		if widest > width {
			return 0, 0, 0, fmt.Errorf("a %d px wide glyph does not fit the %d px sheet", widest-2*OuterPadding, width)
		}
	}
	last := sort.Search(len(optional)+1, func(n int) bool { return layout(n) > maxHeight }) - 1
	if last < 0 {
		return 0, 0, 0, ErrOverBudget
	}
	height := layout(last)
	if bc7 {
		height = maxHeight
	}
	return width, height, last, nil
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
