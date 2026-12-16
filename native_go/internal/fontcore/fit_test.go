package fontcore

import (
	"math"
	"testing"

	"hd2font/native/internal/geometry"
)

func rect(x0, y0, x1, y1 float64) geometry.Path {
	var p geometry.Path
	p.MoveTo(x0, y0)
	p.LineTo(x0, y1)
	p.LineTo(x1, y1)
	p.LineTo(x1, y0)
	p.Close()
	return p
}

// The dash of a pixel font's medium weight was seen inverted in the game where
// the first case puts it.
func TestNudgeTakesGlyphsOffTheSamplingGrid(t *testing.T) {
	for _, c := range []struct {
		path geometry.Path
		upm  uint16
		want bool
	}{{rect(0, 375, 625, 500), 1000, true}, {rect(70, 375, 625, 500), 1000, false}, {rect(0, 768, 1280, 1024), 2048, true}} {
		if got := onGrid(c.path, c.upm); got != c.want {
			t.Errorf("onGrid = %v, want %v", got, c.want)
		}
		moved := nudge(c.path, c.upm)
		if onGrid(moved, c.upm) {
			t.Error("still on the grid")
		}
		if geometry.SignedArea(moved) != geometry.SignedArea(c.path) {
			t.Error("the shape changed")
		}
	}
	if onGrid(nil, 1000) {
		t.Error("an empty glyph is not on the grid")
	}
}

func TestFitGlyphsTellsLettersFromCells(t *testing.T) {
	m := &metrics{count: 8, upm: 1000, advances: []uint16{500, 750, 1000, 1000, 500, 750, 1000, 1000}}
	letters, cells := glyphFit{ratio: .7}, glyphFit{ratio: .9, cell: true}
	got := fitGlyphs(map[rune]uint16{'H': 1, '…': 2, '國': 3, 'ｱ': 4, 'x': 4, 'Ж': 5, '가': 6, 'か': 7}, m, letters, cells)
	for gid, want := range []glyphFit{{}, letters, {}, cells, cells, letters, {}, cells} {
		if got[gid] != want {
			t.Errorf("glyph %d: %v, want %v", gid, got[gid], want)
		}
	}
}

func TestFitBodyMatchesTheGameHanzi(t *testing.T) {
	fit := fitBody([2]float64{-.12, .86}, [2]float64{-.04, .82}, .06, 1000)
	if !fit.cell || math.Abs(fit.ratio-.86/.98) > 1e-9 {
		t.Fatalf("fit = %+v", fit)
	}
	for em, want := range map[float64]float64{-.12: -40, .86: 820} {
		if got := em*1000*fit.ratio + fit.rise; math.Abs(got-want) > .6 {
			t.Errorf("%v em lands at %v, want %v", em, got, want)
		}
	}
	if got, want := 60*fit.ratio+2*fit.expand, 60.; math.Abs(got-want) > 1e-9 {
		t.Errorf("thin stroke is %v units wide, want %v", got, want)
	}
	if heavy := fitBody([2]float64{-.12, .86}, [2]float64{-.04, .82}, .09, 1000); heavy.expand != 0 {
		t.Error("a heavy stroke was expanded, closing its gaps")
	}
	if got := fit.x(500, 1000); got != 500 {
		t.Errorf("the middle of the cell moved to %v", got)
	}
	if fit := fitBody([2]float64{-.08, .84}, [2]float64{-.04, .8}, .06, 1000); fit != (glyphFit{}) {
		t.Errorf("ordinary hanzi were resized: %+v", fit)
	}
}
