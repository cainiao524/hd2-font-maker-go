package atlas

import (
	"bytes"
	"image"
	"math"
	"testing"
)

func TestPlaceInOriginalSlots(t *testing.T) {
	// A fits its 12×12 slot, B's margin overflows its 6×6 slot, C has no new
	// glyph, D's ink is far larger than its slot, and the space has no ink.
	keys := []uint32{' ', 'A', 'B', 'C', 'D'}
	table := tableFixture(keys, 1)
	rows := GlyphHeaderSize + 4*len(keys)
	slot := func(i int, x, y, w, h float64) {
		for j, v := range []float64{x, y, w, h, 1, 2, 9.6} {
			putFloat(table, rows+28*i+4*j, v)
		}
	}
	slot(1, 0, 0, 12, 12)
	slot(2, 20, 0, 6, 6)
	slot(3, 0, 20, 8, 8)
	slot(4, 20, 20, 6, 6)
	before := bytes.Clone(table)

	original := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for i := range original.Pix {
		original.Pix[i] = 0x55
	}
	generated := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for i := range generated.Pix {
		generated.Pix[i] = 0xAA
	}
	glyphs := map[rune]Glyph{
		' ': {Unicode: ' ', Advance: 0.25},
		'A': {Unicode: 'A', Advance: 0.5, AtlasBounds: &Bounds{Left: 2, Top: 2, Right: 12, Bottom: 12}, PlaneBounds: &Bounds{Left: 0.1, Top: -0.6}},
		'B': {Unicode: 'B', Advance: 0.75, AtlasBounds: &Bounds{Left: 30, Top: 30, Right: 40, Bottom: 40}, PlaneBounds: &Bounds{Left: 0.1, Top: -0.6}},
		'D': {Unicode: 'D', Advance: 0.75, AtlasBounds: &Bounds{Left: 40, Top: 40, Right: 60, Bottom: 60}, PlaneBounds: &Bounds{Left: 0.1, Top: -0.6}},
	}
	out, sheet, report, err := PlaceInOriginalSlots(table, original, generated, glyphs)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(table, before) {
		t.Fatal("mutated the original table")
	}
	if report.Placed != 3 || report.Trimmed != 1 || report.Kept != 2 || len(report.TooLarge) != 1 || report.TooLarge[0].Character != "U+0044" {
		t.Fatalf("report = %+v", report)
	}
	if sheet.Rect != original.Rect {
		t.Fatalf("sheet = %v, want the original %v", sheet.Rect, original.Rect)
	}
	if !bytes.Equal(out[:rows], table[:rows]) || !bytes.Equal(out[rows+28*len(keys):], table[rows+28*len(keys):]) {
		t.Fatal("header, keys or kerning changed")
	}
	row := func(i int) [7]float64 {
		var m [7]float64
		for j := range m {
			m[j] = readFloat(out, rows+28*i+4*j)
		}
		return m
	}
	near := func(got, want [7]float64) bool {
		for i := range got {
			if math.Abs(got[i]-want[i]) > 1e-4 {
				return false
			}
		}
		return true
	}
	if got := row(1); !near(got, [7]float64{0, 0, 10, 10, 3.2, -27.2, 16}) {
		t.Errorf("A row = %v", got)
	}
	// B loses 2 px of margin on each side, so its offsets move in by 2 px.
	if got := row(2); !near(got, [7]float64{20, 0, 6, 6, 5.2, -25.2, 24}) {
		t.Errorf("B row = %v, want trimmed evenly into its 6×6 slot", got)
	}
	if got := row(4); !near(got, [7]float64{20, 20, 6, 6, 1, 2, 9.6}) {
		t.Errorf("D row = %v, want the original row", got)
	}
	if got := row(3); !near(got, [7]float64{0, 20, 8, 8, 1, 2, 9.6}) {
		t.Errorf("C row = %v, want the original row", got)
	}
	if got := row(0); got[2] != 0 || got[3] != 0 || got[6] != 8 {
		t.Errorf("space row = %v", got)
	}
	at := func(x, y int) byte { return sheet.Pix[sheet.PixOffset(x, y)] }
	if at(5, 5) != 0xAA || at(25, 5) != 0xAA {
		t.Error("new glyph pixels were not placed in their slots")
	}
	if at(11, 11) != 0 {
		t.Error("the slot outside the smaller new glyph was not cleared")
	}
	if at(26, 0) != 0x55 || at(4, 24) != 0x55 {
		t.Error("pixels outside a redrawn slot, or a kept slot, changed")
	}
}
