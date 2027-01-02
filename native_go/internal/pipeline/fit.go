package pipeline

import (
	"context"
	"encoding/binary"
	"fmt"

	"hd2font/native/internal/fontcore"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

type fittedFace struct {
	face *inventory.Face
	fit  fontcore.Fit
}

// fitToGame draws an oversized font at the size of the game font it replaces.
// Other fonts come back unchanged, as does every font with FitSize off.
func (s *buildState) fitToGame(ctx context.Context, styled, original *inventory.Face) (fittedFace, error) {
	if !s.options.FitSize {
		return fittedFace{styled, fontcore.Fit{Letters: 1, Hanzi: 1}}, nil
	}
	data, fit, err := s.ops.FitToGame(ctx, styled.Data, original.Data)
	if err != nil || fit == (fontcore.Fit{Letters: 1, Hanzi: 1}) {
		return fittedFace{styled, fit}, err
	}
	face, err := inventory.InspectFace(data)
	if err != nil {
		return fittedFace{}, err
	}
	return fittedFace{face, fit}, hasCoverage(face, styled.Chars, "size fitting")
}

// reportedScale leaves an unchanged size out of the report.
func reportedScale(scale float64) float64 {
	if scale == 1 {
		return 0
	}
	return scale
}

// lineLayout is the font whose line metrics a runtime font gets: the imported
// one, unless its lines are tighter than the game's. Stacked labels such as a
// player name over its title are spaced by this and would run together. The key
// is equal for fonts that set the same lines.
func lineLayout(styled, original *inventory.Face) (data []byte, key string) {
	own, key := lineMetrics(styled.Data)
	if game, gameKey := lineMetrics(original.Data); own > 0 && own < game {
		return original.Data, gameKey
	}
	return styled.Data, key
}

// lineMetrics is ascent, descent and gap in ems, 0 for an unreadable font, and
// a key of every metric Conform copies.
func lineMetrics(data []byte) (height float64, key string) {
	f, err := sfntio.Parse(data, 0)
	if err != nil || len(f.Tables["hhea"]) < 10 || len(f.Tables["head"]) < 20 {
		return 0, inventory.Digest(data)
	}
	upm := float64(max(binary.BigEndian.Uint16(f.Tables["head"][18:]), 1))
	var values []float64
	for _, at := range []struct {
		tag     string
		offsets []int
	}{{"hhea", []int{4, 6, 8}}, {"OS/2", []int{68, 70, 72}}} {
		for _, o := range at.offsets {
			if table := f.Tables[at.tag]; len(table) >= o+2 {
				values = append(values, float64(int16(binary.BigEndian.Uint16(table[o:])))/upm)
			}
		}
	}
	return values[0] - values[1] + values[2], fmt.Sprint(values)
}
