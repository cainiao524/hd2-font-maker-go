package atlas

import (
	"bytes"
	"image"
	"math"
	"testing"
)

func TestPlaceInOriginalSlots(t *testing.T) {
	// A fits its 12×12 slot, B's margin overflows its 6×6 slot, C has no new
	// glyph, D is far larger than its slot and moves below, and the space has no ink.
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
	if report != (SlotReport{Placed: 4, Trimmed: 1, Moved: 1, Kept: 1}) {
		t.Fatalf("report = %+v", report)
	}
	if sheet.Rect != image.Rect(0, 0, 32, 64) {
		t.Fatalf("sheet = %v, want the original width and one added row", sheet.Rect)
	}
	if got := readFloat(out, 24); got != 1./64 {
		t.Fatalf("1/height = %v", got)
	}
	if !bytes.Equal(out[:24], table[:24]) || !bytes.Equal(out[28:rows], table[28:rows]) || !bytes.Equal(out[rows+28*len(keys):], table[rows+28*len(keys):]) {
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
	if got := row(4); !near(got, [7]float64{1, 34, 20, 20, 3.2, -27.2, 24}) {
		t.Errorf("D row = %v, want the whole glyph under the original sheet", got)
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
	if at(5, 40) != 0xAA || at(22, 22) != 0 {
		t.Error("the large glyph was not moved out of its slot")
	}
	if at(11, 11) != 0 {
		t.Error("the slot outside the smaller new glyph was not cleared")
	}
	if at(26, 0) != 0x55 || at(4, 24) != 0x55 {
		t.Error("pixels outside a redrawn slot, or a kept slot, changed")
	}
}

// A character a sheet lacks is drawn with the header's copy of the question
// mark, which has to move with it.
func TestMissingCharacterGlyphFollowsTheQuestionMark(t *testing.T) {
	keys := []uint32{'?', 'A'}
	table := tableFixture(keys, 0)
	rows := GlyphHeaderSize + 4*len(keys)
	for j, v := range []float64{50, 60, 20, 30, 1, 2, 9} {
		putFloat(table, rows+4*j, v)
		putFloat(table, 40+4*j, v)
	}
	glyphs := map[rune]Glyph{}
	for i, cp := range []rune{'?', 'A', '!'} { // ! sorts first, so rows shift
		x := float64(10 + 30*i)
		glyphs[cp] = Glyph{Unicode: cp, Advance: .5, AtlasBounds: &Bounds{Left: x, Top: 5, Right: x + 10, Bottom: 25}, PlaneBounds: &Bounds{Left: .1, Top: -.6}}
	}
	out, err := ReplaceMatchingGlyphTable(table, 128, 64, glyphs, nil, '!')
	if err != nil {
		t.Fatal(err)
	}
	if got := [2]float64{readFloat(out, 40), readFloat(out, 44)}; got != [2]float64{10, 5} {
		t.Errorf("missing-character glyph is at %v, want the new question mark at 10, 5", got)
	}
}

// Two fields that each read as far outside can blend into ink where slots meet.
func TestGreyEdgeLeavesNothingToBlend(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			copy(img.Pix[img.PixOffset(x, y):], []byte{48, 48, 255, 48})
		}
	}
	inner := img.PixOffset(3, 3)
	copy(img.Pix[inner:], []byte{112, 112, 234, 112}) // near the outline: kept
	edge := img.PixOffset(0, 4)
	copy(img.Pix[edge:], []byte{80, 80, 255, 80})
	greyEdge(img, img.Rect)
	if got := img.Pix[inner+2]; got != 234 {
		t.Errorf("a texel next to the outline lost its corner data: %d", got)
	}
	for _, at := range []int{edge, img.PixOffset(5, 7)} {
		neighbour := [3]int{255, 0, 0}
		var mixed [3]int
		for c := range 3 {
			mixed[c] = (int(img.Pix[at+c]) + neighbour[c]) / 2
		}
		if m := median3(mixed[0], mixed[1], mixed[2]); m > 64 {
			t.Errorf("blending with a neighbour gives %d", m)
		}
	}
}
