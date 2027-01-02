package pipeline

import (
	"bytes"
	"context"
	"encoding/binary"
	"sync/atomic"
	"testing"

	"hd2font/native/internal/fontcore"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

func TestLineLayoutIsNeverTighterThanTheGame(t *testing.T) {
	face := func(upm uint16, gap int16) *inventory.Face {
		data, err := syntheticFont("Lines", 400, upm, []rune{'A'})
		if err != nil {
			t.Fatal(err)
		}
		f, err := sfntio.Parse(data, 0)
		if err != nil {
			t.Fatal(err)
		}
		binary.BigEndian.PutUint16(f.Tables["hhea"][8:], uint16(gap))
		data, err = f.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		return &inventory.Face{Data: data}
	}
	tight, loose, game := face(1000, 0), face(2000, 2400), face(1000, 1000)
	if got, _ := lineLayout(tight, game); !bytes.Equal(got, game.Data) {
		t.Error("tight lines kept")
	}
	if got, _ := lineLayout(loose, game); !bytes.Equal(got, loose.Data) {
		t.Error("the font's own looser lines were replaced")
	}
}

func TestOtherLanguagesFillOnlyTheChosenSheets(t *testing.T) {
	data, err := syntheticFont("Wide", 400, 1000, []rune("A弹彈あ한"))
	if err != nil {
		t.Fatal(err)
	}
	face, err := inventory.InspectFace(data)
	if err != nil {
		t.Fatal(err)
	}
	wanted := keyList([]rune("弹彈あ한龘")) // the font has no 龘
	for _, c := range []struct {
		fill  []string
		group string
		want  int
	}{
		{nil, "sc", 4}, {nil, "jp", 4}, {nil, "ko", 4}, {nil, "tc", 4}, {nil, "latin", 0}, {nil, "ru", 0},
		{[]string{}, "sc", 0}, {[]string{"tc"}, "tc", 4}, {[]string{"tc"}, "sc", 0}, {[]string{"latin"}, "latin", 0},
	} {
		s := &buildState{base: face, sources: []weightSource{{face: face}}, options: Options{FillLanguages: c.fill}}
		use := inventory.AtlasSelection{Group: c.group, Template: &inventory.Face{}}
		if got := s.otherLanguageKeys(use, []uint32{'A'}, wanted); len(got) != c.want {
			t.Errorf("fill %v, sheet %s: %d characters, want %d", c.fill, c.group, len(got), c.want)
		}
	}
}

type shrinkingOps struct {
	fakeOps
	fits atomic.Int32
}

func (o *shrinkingOps) FitToGame(_ context.Context, data, _ []byte) ([]byte, fontcore.Fit, error) {
	o.fits.Add(1)
	return data, fontcore.Fit{Letters: .75, Hanzi: 1}, nil
}

func TestFitSizeIsOptional(t *testing.T) {
	for _, on := range []bool{true, false} {
		inv, opts := pipelineFixture(t)
		if !opts.FitSize {
			t.Fatal("size fitting is not the default")
		}
		opts.FitSize = on
		ops := &shrinkingOps{}
		report, err := build(t.Context(), inv, ops, opts, nil, (&fakeAtlas{}).generate)
		if err != nil {
			t.Fatal(err)
		}
		if (ops.fits.Load() > 0) != on {
			t.Errorf("FitSize %v: fitted %d times", on, ops.fits.Load())
		}
		for _, row := range report.StyleAdaptation {
			if (row.LetterScale == .75) != on || row.HanziScale != 0 {
				t.Errorf("FitSize %v: reported scales %v, %v", on, row.LetterScale, row.HanziScale)
			}
		}
	}
}
