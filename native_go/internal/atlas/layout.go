package atlas

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"sort"
)

// SlotReport counts what PlaceInOriginalSlots did with each original key.
type SlotReport struct {
	// Placed glyphs were drawn into their original slot. Trimmed is the part of
	// those that were larger than the slot and lost distance-field margin.
	Placed  int `json:"placed"`
	Trimmed int `json:"trimmed"`
	// Kept keys keep the game's original row and pixels: no new glyph drew
	// them, or the new glyph's ink is too large for the slot. TooLarge lists
	// the second kind, largest first.
	Kept     int          `json:"kept"`
	TooLarge []CropSample `json:"too_large,omitempty"`
}

// CropSample is how many pixels one glyph's ink exceeds its original slot.
type CropSample struct {
	Character string  `json:"character"`
	Width     float64 `json:"width"`
	Height    float64 `json:"height"`
}

// inkTolerance is how many pixels of ink a glyph may lose to fit its slot.
const inkTolerance = 2

// PlaceInOriginalSlots redraws a sheet without changing its layout: the same
// size, the same keys in the same order, and every glyph in the rectangle the
// original table gives that key. The shipping slots are tight around the ink,
// while generated glyphs carry PixelRange/2 of distance field on every side,
// so a larger glyph is trimmed evenly from both sides: the margin goes first.
// A glyph whose ink is more than inkTolerance larger than its slot, a key no
// new glyph draws, and a slot that is empty while the new glyph has ink all
// keep the original row and pixels. Header and kerning stay byte-identical.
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
		if slot.Empty() {
			report.Kept++
			continue
		}
		inkW, inkH := m[2]-PixelRange-float64(slot.Dx()), m[3]-PixelRange-float64(slot.Dy())
		if inkW > inkTolerance || inkH > inkTolerance {
			report.Kept++
			report.TooLarge = append(report.TooLarge, CropSample{fmt.Sprintf("U+%04X", cp), max(inkW, 0), max(inkH, 0)})
			continue
		}
		src := pixelBox(m[0], m[1], m[2], m[3])
		fx, fy := m[0]-float64(src.Min.X), m[1]-float64(src.Min.Y)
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
		putMetrics(out, off, [7]float64{float64(slot.Min.X) + fx, float64(slot.Min.Y) + fy, w, h, m[4] + float64(cutX), m[5] + float64(cutY), m[6]})
		report.Placed++
	}
	sort.Slice(report.TooLarge, func(i, j int) bool {
		return max(report.TooLarge[i].Width, report.TooLarge[i].Height) > max(report.TooLarge[j].Width, report.TooLarge[j].Height)
	})
	return out, sheet, report, nil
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
