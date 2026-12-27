package atlas

import (
	"errors"
	"image"
	"testing"
)

func sheet(width, height int) *Result {
	return &Result{Image: image.NewNRGBA(image.Rect(0, 0, width, height))}
}

func TestGrowHeightWidensOnlyPastTheLimit(t *testing.T) {
	var sizes [][2]int
	run := func(width, height int) (*Result, error) {
		sizes = append(sizes, [2]int{width, height})
		if width < 4096 {
			return nil, errors.New("Error: Could not fit 19420 out of 30764 glyphs into the atlas.")
		}
		return sheet(width, height), nil
	}
	result, err := growHeight(run, 2048, 2304, MaxSheetPixels)
	if err != nil {
		t.Fatal(err)
	}
	if b := result.Image.Bounds(); b.Dx() != 4096 || b.Dy() != 2304 {
		t.Fatalf("sheet = %v, want 4096 wide from the original height", b)
	}
	for _, size := range sizes {
		if size[0] == 2048 && size[1] > maxSheetSide {
			t.Fatalf("asked for %v, past the height limit", size)
		}
	}
	if last := sizes[len(sizes)-2]; last[0] != 2048 {
		t.Fatalf("widened before reaching the height limit: %v", sizes)
	}
}

func TestGrowHeightStopsAtTheTextureBudget(t *testing.T) {
	var sizes [][2]int
	run := func(width, height int) (*Result, error) {
		sizes = append(sizes, [2]int{width, height})
		return nil, errors.New("Error: Could not fit 9000 out of 16201 glyphs into the atlas.")
	}
	_, err := growHeight(run, 2048, 2304, MaxSheetPixels)
	if !errors.Is(err, ErrOverBudget) {
		t.Fatalf("err = %v, want ErrOverBudget", err)
	}
	for _, size := range sizes {
		if size[0]*size[1] > MaxSheetPixels {
			t.Fatalf("asked for %v, past the texture budget", size)
		}
	}
}

func TestCanvasStartsWhereTheGlyphsFit(t *testing.T) {
	for _, c := range []struct{ width, height, count int }{{2048, 2304, 13000}, {1024, 256, 10400}, {512, 256, 4200}, {512, 256, 250}} {
		w, h := canvas(c.width, c.height, c.count)
		if w%c.width != 0 || h < c.height || h > maxSheetSide || w*h < c.count*looseGlyphPixels {
			t.Errorf("%+v starts at %dx%d", c, w, h)
		}
	}
}

func TestHopelessSheetIsNotGenerated(t *testing.T) {
	run := func(int, int) (*Result, error) {
		t.Error("the generator was called")
		return nil, errors.New("unused")
	}
	_, err := fitSheet(run, Options{Width: 512, Height: 256, MaxHeight: 14848, Keys: make([]rune, 10400)})
	if !errors.Is(err, ErrOverBudget) {
		t.Fatalf("err = %v, want ErrOverBudget", err)
	}
}

// A first guess near the height limit that is a little short goes on at double
// width, where the same number of pixels is within the budget.
func TestGrowHeightWidensFromTheAreaItReached(t *testing.T) {
	run := func(width, height int) (*Result, error) {
		if width*height < 2048*15200 {
			return nil, errors.New("Error: Could not fit 235 out of 14525 glyphs into the atlas.")
		}
		return sheet(width, height), nil
	}
	result, err := growHeight(run, 2048, 14912, 2*MaxSheetPixels)
	if err != nil {
		t.Fatal(err)
	}
	if b := result.Image.Bounds(); b.Dx() != 4096 {
		t.Fatalf("sheet = %v, want 4096 wide", b)
	}
}
