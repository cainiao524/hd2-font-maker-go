package fontcore

import (
	"encoding/binary"
	"maps"
	"slices"
	"testing"
	"unicode/utf16"

	"hd2font/native/internal/geometry"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

// boxFont draws each character as one rectangle, deliberately reversed for
// TrueType, on a 1024-unit em.
func boxFont(t *testing.T, name string, boxes map[rune][4]float64) []byte {
	t.Helper()
	be := binary.BigEndian
	cps := slices.Sorted(maps.Keys(boxes))
	cmap := map[rune]uint16{}
	glyphs := []sfntio.Glyph{{}}
	advances, bearings := []uint16{512}, []int16{0}
	for i, cp := range cps {
		b := boxes[cp]
		cmap[cp] = uint16(i + 1)
		var path geometry.Path
		if b[2] > b[0] {
			path.MoveTo(b[0], b[1])
			path.LineTo(b[2], b[1])
			path.LineTo(b[2], b[3])
			path.LineTo(b[0], b[3])
			path.Close()
		}
		g, err := sfntio.EncodeGlyph(path)
		if err != nil {
			t.Fatal(err)
		}
		glyphs, advances, bearings = append(glyphs, g), append(advances, 640), append(bearings, int16(b[0]))
	}
	head := make([]byte, 54)
	be.PutUint32(head, 0x10000)
	be.PutUint32(head[12:], 0x5F0F3CF5)
	be.PutUint16(head[18:], 1024)
	hhea := make([]byte, 36)
	be.PutUint32(hhea, 0x10000)
	be.PutUint16(hhea[4:], 896)
	be.PutUint16(hhea[34:], uint16(len(glyphs)))
	maxp := make([]byte, 32)
	be.PutUint32(maxp, 0x10000)
	be.PutUint16(maxp[4:], uint16(len(glyphs)))
	text := utf16.Encode([]rune(name))
	names := be.AppendUint16(be.AppendUint16(be.AppendUint16(nil, 0), 2), 30)
	for _, id := range []uint16{1, 4} {
		for _, v := range []uint16{3, 1, 0x409, id, uint16(2 * len(text)), 0} {
			names = be.AppendUint16(names, v)
		}
	}
	for _, u := range text {
		names = be.AppendUint16(names, u)
	}
	os2 := make([]byte, 96)
	be.PutUint16(os2[4:], 400)
	f := &sfntio.Font{Version: 0x10000, Tables: map[string][]byte{
		"head": head, "hhea": hhea, "maxp": maxp, "OS/2": os2, "name": names, "post": make([]byte, 32), "cmap": sfntio.UnicodeCmap(cmap),
		"hmtx": make([]byte, 4*len(glyphs)),
	}}
	if err := setTTFGlyphs(f, glyphs, advances, bearings, false); err != nil {
		t.Fatal(err)
	}
	data, err := f.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func glyphBox(t *testing.T, data []byte, cp rune) [4]float64 {
	t.Helper()
	f, err := sfntio.Parse(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	m, err := fontMetrics(f)
	if err != nil {
		t.Fatal(err)
	}
	face, err := inventory.InspectFace(data)
	if err != nil {
		t.Fatal(err)
	}
	path, err := glyphPath(f, m, face.Cmap[cp])
	if err != nil {
		t.Fatal(err)
	}
	box, _ := pathBox(path)
	return box
}
