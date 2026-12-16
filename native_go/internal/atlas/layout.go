package atlas

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"slices"
	"sort"
)

// SlotReport counts what PlaceInOriginalSlots did with each original key.
type SlotReport struct {
	// Placed glyphs were drawn, in their original slot or below it. Trimmed is
	// the part of those that lost some empty distance-field margin.
	Placed  int `json:"placed"`
	Trimmed int `json:"trimmed"`
	// Moved glyphs did not fit their original slot and are drawn in rows added
	// under the original sheet.
	Moved int `json:"moved,omitempty"`
	// Kept keys keep the game's original row and pixels: no new glyph drew them.
	Kept int `json:"kept"`
}

// maxTrim is how many pixels of width or height a glyph may lose to fit its
// slot. Generated glyphs carry PixelRange/2 of empty distance field on every
// side, so this never reaches the ink and leaves room for antialiasing.
const maxTrim = 5

// PlaceInOriginalSlots redraws a sheet in its shipping layout: the same width,
// the same keys in the same order, and every glyph that fits in the rectangle
// the original table gives that key. The shipping slots are tight around the
// ink, so a slightly larger glyph loses empty margin evenly from both sides. A
// glyph that would lose more is drawn in rows added under the original sheet,
// which then grows taller; a font with wide letters is therefore applied to
// every key instead of being mixed with the game's letters. Keys no new glyph
// draws keep the original row and pixels. Kerning stays byte-identical, and the
// header changes only in the sheet height and its copy of the default glyph.
func PlaceInOriginalSlots(table []byte, original *image.NRGBA, generated *image.NRGBA, glyphs map[rune]Glyph) ([]byte, *image.NRGBA, SlotReport, error) {
	var report SlotReport
	keys, err := GlyphKeys(table)
	if err != nil {
		return nil, nil, report, err
	}
	if original == nil || generated == nil {
		return nil, nil, report, fmt.Errorf("original and generated sheets are required")
	}
	out := bytes.Clone(table)
	sheet := image.NewNRGBA(original.Rect)
	copy(sheet.Pix, original.Pix)
	base := GlyphHeaderSize + 4*len(keys)
	type overflow struct {
		off int
		m   [7]float64
		src image.Rectangle
	}
	var moved []overflow
	for i, cp := range keys {
		off := base + 28*i
		if cp > math.MaxInt32 {
			report.Kept++
			continue
		}
		g, ok := glyphs[rune(cp)]
		if !ok {
			report.Kept++
			continue
		}
		m, err := Metrics(g)
		if err != nil {
			return nil, nil, report, err
		}
		if g.AtlasBounds == nil {
			// A blank glyph (a space) needs no pixels, only its new advance.
			putMetrics(out, off, m)
			report.Placed++
			continue
		}
		slot := pixelBox(readFloat(table, off), readFloat(table, off+4), readFloat(table, off+8), readFloat(table, off+12))
		src := pixelBox(m[0], m[1], m[2], m[3])
		fx, fy := m[0]-float64(src.Min.X), m[1]-float64(src.Min.Y)
		if m[2]-float64(slot.Dx()) > maxTrim || m[3]-float64(slot.Dy()) > maxTrim {
			if !slot.Empty() {
				clearBox(sheet, slot)
			}
			moved = append(moved, overflow{off, m, src})
			report.Moved++
			report.Placed++
			continue
		}
		// Whole pixels trimmed from the left and top; the rest falls off the
		// right and bottom, so the glyph stays centred in its slot.
		cutX := max(0, int(math.Floor((m[2]+fx-float64(slot.Dx()))/2)))
		cutY := max(0, int(math.Floor((m[3]+fy-float64(slot.Dy()))/2)))
		w := min(m[2]-float64(cutX), float64(slot.Dx())-fx)
		h := min(m[3]-float64(cutY), float64(slot.Dy())-fy)
		if w < m[2] || h < m[3] {
			report.Trimmed++
		}
		from := image.Rect(src.Min.X+cutX, src.Min.Y+cutY, src.Min.X+cutX+slot.Dx(), src.Min.Y+cutY+slot.Dy())
		clearBox(sheet, slot)
		copyBox(sheet, slot.Min, generated, from.Intersect(src))
		greyEdge(sheet, image.Rectangle{Min: slot.Min, Max: slot.Min.Add(from.Intersect(src).Size())})
		putMetrics(out, off, [7]float64{float64(slot.Min.X) + fx, float64(slot.Min.Y) + fy, w, h, m[4] + float64(cutX), m[5] + float64(cutY), m[6]})
		report.Placed++
	}
	if len(moved) == 0 {
		followDefaultGlyph(table, out)
		return out, sheet, report, nil
	}
	// Tallest first, left to right: simple rows waste little with one font.
	sort.SliceStable(moved, func(i, j int) bool { return moved[i].src.Dy() > moved[j].src.Dy() })
	width, height := sheet.Rect.Dx(), sheet.Rect.Dy()
	at := make([]image.Point, len(moved))
	x, y, row := OuterPadding, height+GlyphPadding, 0
	for i, g := range moved {
		if g.src.Dx()+2*OuterPadding > width {
			return nil, nil, report, fmt.Errorf("a %d px wide glyph does not fit the %d px sheet", g.src.Dx(), width)
		}
		if x+g.src.Dx()+OuterPadding > width {
			x, y, row = OuterPadding, y+row+GlyphPadding, 0
		}
		at[i] = image.Pt(x, y)
		x += g.src.Dx() + GlyphPadding
		row = max(row, g.src.Dy())
	}
	height = (y + row + OuterPadding + 63) &^ 63
	if height > maxSheetSide || width*height > MaxSheetPixels {
		return nil, nil, report, ErrOverBudget
	}
	grown := image.NewNRGBA(image.Rect(0, 0, width, height))
	copy(grown.Pix, sheet.Pix)
	for i, g := range moved {
		copyBox(grown, at[i], generated, g.src)
		greyEdge(grown, image.Rectangle{Min: at[i], Max: at[i].Add(g.src.Size())})
		m := g.m
		m[0], m[1] = float64(at[i].X)+m[0]-float64(g.src.Min.X), float64(at[i].Y)+m[1]-float64(g.src.Min.Y)
		putMetrics(out, g.off, m)
	}
	putFloat(out, 24, 1/float64(height))
	followDefaultGlyph(table, out)
	return out, grown, report, nil
}

// followDefaultGlyph keeps the header's missing-character glyph, a copy of one
// key's row, pointing at that key's new drawing. Left alone it would cut a
// piece of whatever the new sheet has at the old place.
func followDefaultGlyph(table, out []byte) {
	const at, size = 40, 28
	if readFloat(table, at+8) <= 0 {
		return // draws nothing
	}
	keys, err := GlyphKeys(table)
	if err != nil {
		return
	}
	redrawn, err := GlyphKeys(out)
	if err != nil {
		return
	}
	base := GlyphHeaderSize + 4*len(keys)
	for i, cp := range keys {
		off := base + size*i
		if !bytes.Equal(table[off:off+16], table[at:at+16]) {
			continue
		}
		if j := slices.Index(redrawn, cp); j >= 0 {
			off = GlyphHeaderSize + 4*len(redrawn) + size*j
			copy(out[at:at+size], out[off:off+size])
			return
		}
	}
}

// Distance-field values of a point 1 and 2 px outside an outline.
const (
	onePixelOut = 96
	twoPixelOut = 64
)

// greyEdge makes the colour channels of a glyph's surroundings agree. Away
// from the outline a multi-channel field holds values such as (0,0,255), whose
// median is right on its own; next to a neighbouring slot's (255,0,0) the
// game's texture filter blends the two into a false line. The alpha channel has
// the true distance.
func greyEdge(img *image.NRGBA, box image.Rectangle) {
	box = box.Intersect(img.Rect)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			limit := uint8(twoPixelOut)
			if x == box.Min.X || y == box.Min.Y || x == box.Max.X-1 || y == box.Max.Y-1 {
				limit = onePixelOut
			}
			p := img.Pix[img.PixOffset(x, y):]
			if a := p[3]; a <= limit {
				p[0], p[1], p[2] = a, a, a
			}
		}
	}
}

// pixelBox is the whole-pixel rectangle covering a glyph's atlas bounds.
func pixelBox(x, y, w, h float64) image.Rectangle {
	if w <= 0 || h <= 0 {
		return image.Rectangle{}
	}
	return image.Rect(int(math.Floor(x)), int(math.Floor(y)), int(math.Ceil(x+w)), int(math.Ceil(y+h)))
}

// clearBox sets a slot to the distance field's "far outside" value.
func clearBox(img *image.NRGBA, box image.Rectangle) {
	box = box.Intersect(img.Rect)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		row := img.Pix[img.PixOffset(box.Min.X, y):img.PixOffset(box.Max.X, y)]
		clear(row)
	}
}

func copyBox(dst *image.NRGBA, at image.Point, src *image.NRGBA, box image.Rectangle) {
	box = box.Intersect(src.Rect)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		dy := at.Y + y - box.Min.Y
		if dy < dst.Rect.Min.Y || dy >= dst.Rect.Max.Y {
			continue
		}
		for x := box.Min.X; x < box.Max.X; x++ {
			dx := at.X + x - box.Min.X
			if dx < dst.Rect.Min.X || dx >= dst.Rect.Max.X {
				continue
			}
			copy(dst.Pix[dst.PixOffset(dx, dy):dst.PixOffset(dx, dy)+4], src.Pix[src.PixOffset(x, y):src.PixOffset(x, y)+4])
		}
	}
}
