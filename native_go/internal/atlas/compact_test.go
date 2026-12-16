package atlas

import (
	"errors"
	"image"
	"testing"
)

func TestCompactUsesTheWholeWidth(t *testing.T) {
	const size, count = 20, 12
	src := image.NewNRGBA(image.Rect(0, 0, 100, 1024))
	glyphs := map[rune]Glyph{' ': {Unicode: ' ', Advance: .5}}
	for i := range count { // one column, the rest of the width empty
		box := image.Rect(1, 1+i*(size+2), 1+size, 1+i*(size+2)+size)
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				for c := range 4 {
					src.Pix[src.PixOffset(x, y)+c] = uint8(i + 1)
				}
			}
		}
		glyphs[rune('a'+i)] = Glyph{Unicode: rune('a' + i), AtlasBounds: &Bounds{Left: 1.5, Top: float64(box.Min.Y) + .5, Right: size + .5, Bottom: float64(box.Max.Y) - .5}}
	}
	out, err := compact(&Result{Image: src, Pixels: src.Pix, Glyphs: glyphs}, 100, 1024, nil)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := out.Image.Rect.Dx(), out.Image.Rect.Dy(); w != 100 || h != 128 {
		t.Fatalf("sheet is %dx%d", w, h)
	}
	for i := range count {
		b := out.Glyphs[rune('a'+i)].AtlasBounds
		for _, at := range [][2]float64{{b.Left, b.Top}, {b.Right - .5, b.Bottom - .5}} {
			if got := out.Image.Pix[out.Image.PixOffset(int(at[0]), int(at[1]))]; got != uint8(i+1) {
				t.Errorf("glyph %d draws %d", i, got)
			}
		}
		if b.Right-b.Left != size-1 || b.Bottom-b.Top != size-1 {
			t.Errorf("glyph %d changed size: %v", i, *b)
		}
	}
	if glyphs['b'].AtlasBounds.Left != 1.5 {
		t.Error("the input was modified")
	}
}

func TestCompactCropsOnlyEmptyField(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	// Ink field in 10..29; the glyph's box leaves 5 empty px on the left and
	// top, 1 on the right and bottom.
	for y := 10; y < 30; y++ {
		for x := 10; x < 30; x++ {
			src.Pix[src.PixOffset(x, y)+3] = 200
		}
	}
	out, err := compact(&Result{Image: src, Glyphs: map[rune]Glyph{'a': {Unicode: 'a', AtlasBounds: &Bounds{Left: 5, Top: 5, Right: 31, Bottom: 31}, PlaneBounds: &Bounds{Left: 0, Top: -1, Right: 1, Bottom: 0}}}}, 64, 64, nil)
	if err != nil {
		t.Fatal(err)
	}
	g := out.Glyphs['a']
	if w, h := g.AtlasBounds.Right-g.AtlasBounds.Left, g.AtlasBounds.Bottom-g.AtlasBounds.Top; w != 24 || h != 24 {
		t.Fatalf("cropped to %vx%v, want 24x24", w, h)
	}
	if *g.PlaneBounds != (Bounds{Left: 2. / EmSize, Top: -1 + 2./EmSize, Right: 1, Bottom: 0}) {
		t.Errorf("the glyph moved on the page: %+v", *g.PlaneBounds)
	}
	if a := out.Image.Pix[out.Image.PixOffset(int(g.AtlasBounds.Left)+3, int(g.AtlasBounds.Top)+3)+3]; a != 200 {
		t.Errorf("ink starts at the wrong place: alpha %d", a)
	}
}

func TestCompactDropsTheLeastWantedFirst(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1024, 64))
	glyphs := map[rune]Glyph{}
	var optional []rune
	for i := range 20 {
		cp := rune('z' - i) // the order of wanting is not the character order
		x := float64(50 * i)
		glyphs[cp] = Glyph{Unicode: cp, AtlasBounds: &Bounds{Left: x, Right: x + 40, Bottom: 60}, PlaneBounds: &Bounds{}}
		if i >= 2 {
			optional = append(optional, cp)
		}
	}
	for i := range src.Pix {
		src.Pix[i] = 200 // nothing to crop
	}
	out, err := compact(&Result{Image: src, Glyphs: glyphs}, 100, 256, optional) // two in a row, four rows
	if err != nil {
		t.Fatal(err)
	}
	if h := out.Image.Rect.Dy(); h > 256 || len(out.Glyphs) != 8 || out.Report.TrimmedToOriginal != 12 {
		t.Fatalf("kept %d, dropped %d, height %d", len(out.Glyphs), out.Report.TrimmedToOriginal, h)
	}
	for i := range 8 {
		if _, ok := out.Glyphs[rune('z'-i)]; !ok {
			t.Errorf("%c was dropped before less wanted ones", 'z'-i)
		}
	}
	if _, err := compact(&Result{Image: src, Glyphs: glyphs}, 100, 64, nil); !errors.Is(err, ErrOverBudget) {
		t.Errorf("required glyphs past the limit: err = %v", err)
	}
}
