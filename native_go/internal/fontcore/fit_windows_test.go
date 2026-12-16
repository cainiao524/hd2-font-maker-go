//go:build windows && amd64

package fontcore

import (
	"bytes"
	"context"
	"math"
	"testing"
)

func TestFitToGameMatchesCapitalsAndHanzi(t *testing.T) {
	p, ctx := processor(t), context.Background()
	with := func(hanzi [4]float64, others map[rune][4]float64) map[rune][4]float64 {
		for _, cp := range bodySample {
			others[cp] = hanzi
		}
		return others
	}
	big := boxFont(t, "Big", with([4]float64{0, -128, 640, 896}, map[rune][4]float64{'H': {0, 0, 640, 896}, '7': {0, 0, 640, 896}, '가': {0, -64, 640, 896}}))
	game := boxFont(t, "Game", with([4]float64{40, -64, 600, 832}, map[rune][4]float64{'H': {72, 0, 560, 640}}))
	out, fit, err := p.FitToGame(ctx, big, game)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(fit.Letters-640./896) > 1e-6 || math.Abs(fit.Hanzi-896./1024) > 1e-6 {
		t.Fatalf("fit = %+v", fit)
	}
	for cp, want := range map[rune][4]float64{'H': {0, 0, 457, 640}, '7': {0, 0, 457, 640}, '國': {}, '回': {40, -64, 600, 832}, '가': {0, -64, 640, 896}} {
		if got := glyphBox(t, out, cp); got != want {
			t.Errorf("%c box = %v, want %v", cp, got, want)
		}
	}
	// A font of ordinary proportions keeps its own size.
	plain := boxFont(t, "Plain", with([4]float64{40, -80, 600, 860}, map[rune][4]float64{'H': {72, 0, 640, 740}}))
	if out, fit, err := p.FitToGame(ctx, plain, game); err != nil || fit != (Fit{1, 1}) || !bytes.Equal(out, plain) {
		t.Fatalf("ordinary font was resized: %+v, err %v", fit, err)
	}
}

func TestConformKeepsPixelLettersOffTheGrid(t *testing.T) {
	p := processor(t)
	font := boxFont(t, "Grid", map[rune][4]float64{'-': {0, 384, 640, 512}})
	for _, ttf := range []bool{true, false} {
		for _, outlines := range []bool{true, false} {
			out, _, err := p.Conform(context.Background(), font, ttf, 1000, nil, outlines)
			if err != nil {
				t.Fatal(err)
			}
			_, raw, err := canonicalFont(out, 0)
			if err != nil {
				t.Fatal(err)
			}
			hb, err := p.HB.NewFace(raw, 0)
			if err != nil {
				t.Fatal(err)
			}
			path, err := hb.Draw(1, 0)
			hb.Close()
			if err != nil {
				t.Fatal(err)
			}
			if len(path) == 0 || onGrid(path, 1000) {
				t.Errorf("ttf=%v outlines=%v: dash would be drawn inverted", ttf, outlines)
			}
		}
	}
}

// Strokes of a pixel font's hanzi are hairlines: thinning them for the game's
// regular weight turned them grey on screen.
func TestStyleDoesNotThinHairlines(t *testing.T) {
	p, ctx := processor(t), context.Background()
	for height, kept := range map[float64]bool{64: true, 128: false} {
		boxes := map[rune][4]float64{}
		for _, cp := range strokeSample {
			boxes[cp] = [4]float64{0, 0, 960, height}
		}
		font := boxFont(t, "Strokes", boxes)
		prepared, err := p.Prepare(ctx, font, 0, nil, true)
		if err != nil {
			t.Fatal(err)
		}
		out, _, err := p.Style(ctx, prepared, 300, false, true)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(out, prepared) != kept {
			t.Errorf("stroke of %v units: kept = %v, want %v", height, !kept, kept)
		}
	}
}
