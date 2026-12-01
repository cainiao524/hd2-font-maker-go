package pipeline

import (
	"encoding/binary"
	"fmt"
	"sort"

	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

// stripEmptyGlyphs removes cmap entries whose TrueType glyph has no outline.
// The engine can then fall through to the next font instead of drawing a blank.
// CFF fonts without a glyf table are left unchanged.
func stripEmptyGlyphs(data []byte) ([]byte, []rune, error) {
	font, err := sfntio.Parse(data, 0)
	if err != nil {
		return nil, nil, err
	}
	empty := emptyGlyphIDs(font)
	if len(empty) == 0 {
		return data, nil, nil
	}
	face, err := inventory.InspectFace(data)
	if err != nil {
		return nil, nil, err
	}
	mapping := make(map[rune]uint16, len(face.Cmap))
	var removed []rune
	for cp, gid := range face.Cmap {
		if empty[gid] {
			removed = append(removed, cp)
			continue
		}
		mapping[cp] = gid
	}
	if len(removed) == 0 || len(mapping) == 0 {
		return data, nil, nil
	}
	sort.Slice(removed, func(i, j int) bool { return removed[i] < removed[j] })
	font.Tables["cmap"] = sfntio.UnicodeCmap(mapping)
	out, err := font.Bytes()
	if err != nil {
		return nil, nil, err
	}
	return out, removed, nil
}

func emptyGlyphIDs(font *sfntio.Font) map[uint16]bool {
	loca, glyf, head := font.Tables["loca"], font.Tables["glyf"], font.Tables["head"]
	if len(loca) < 4 || len(glyf) == 0 || len(head) < 52 {
		return nil
	}
	wide := binary.BigEndian.Uint16(head[50:]) == 1
	var count int
	if wide {
		count = len(loca)/4 - 1
	} else {
		count = len(loca)/2 - 1
	}
	if count <= 0 {
		return nil
	}
	at := func(i int) int {
		if wide {
			return int(binary.BigEndian.Uint32(loca[4*i:]))
		}
		return int(binary.BigEndian.Uint16(loca[2*i:])) * 2
	}
	out := map[uint16]bool{}
	for i := 0; i < count; i++ {
		start, end := at(i), at(i+1)
		if end < start || end > len(glyf) {
			out[uint16(i)] = true
			continue
		}
		if end-start < 10 {
			out[uint16(i)] = true
			continue
		}
		contours := int16(binary.BigEndian.Uint16(glyf[start:]))
		if contours == 0 {
			out[uint16(i)] = true
		}
	}
	return out
}

func (s *buildState) noteEmpty(name string, removed []rune) {
	if len(removed) == 0 {
		return
	}
	s.report.EmptyGlyphs = append(s.report.EmptyGlyphs, fmt.Sprintf("%s:%d", name, len(removed)))
}
