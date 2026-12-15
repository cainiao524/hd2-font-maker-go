package pipeline

import (
	"context"
	"encoding/binary"
	"os"
	"testing"

	"hd2font/native/internal/atlas"
	"hd2font/native/internal/cffconv"
	"hd2font/native/internal/geometry"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

func TestCFFBlankGlyphIsRemovedAndWhitespaceStays(t *testing.T) {
	raw := cffOTF(t, []cffGlyph{
		{cp: 'A', path: squarePath()},
		{cp: 'B'},
		{cp: ' '},
		{cp: 0x200B},
	})
	out, removed, err := stripEmptyGlyphs(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != 'B' {
		t.Fatalf("removed = %q", string(removed))
	}
	face, err := inventory.InspectFace(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := face.Chars['A']; !ok {
		t.Fatal("real CFF glyph was removed")
	}
	if _, ok := face.Chars['B']; ok {
		t.Fatal("blank CFF glyph stayed in the cmap")
	}
	if _, ok := face.Chars[' ']; !ok {
		t.Fatal("space was removed")
	}
	if _, ok := face.Chars[0x200B]; !ok {
		t.Fatal("zero-width space was removed")
	}
	if !faceDraws(faceFrom(t, raw), 'A') || faceDraws(faceFrom(t, raw), 'B') {
		t.Fatal("atlas coverage counted a blank CFF glyph or missed a real one")
	}
	if !faceDraws(faceFrom(t, raw), ' ') {
		t.Fatal("space stopped counting as a legitimate empty glyph")
	}
}

func TestCFFRealGlyphsAreUnchanged(t *testing.T) {
	raw := cffOTF(t, []cffGlyph{{cp: 'A', path: squarePath()}, {cp: 'C', path: squarePath()}})
	out, removed, err := stripEmptyGlyphs(raw)
	if err != nil {
		t.Fatal(err)
	}
	if removed != nil || len(out) != len(raw) {
		t.Fatalf("real CFF font changed: removed %v", removed)
	}
}

func TestCIDKeyedCFFBlankGlyphIsRemoved(t *testing.T) {
	base, err := syntheticFont("CFF Large CID", 400, 1000, []rune{'A'})
	if err != nil {
		t.Fatal(err)
	}
	f, err := sfntio.Parse(base, 0)
	if err != nil {
		t.Fatal(err)
	}
	const count = 64608
	emptyCS := mustCharstring(t, nil)
	drawnCS := mustCharstring(t, squarePath())
	charstrings := make([][]byte, count)
	for i := range charstrings {
		charstrings[i] = emptyCS
	}
	charstrings[1] = drawnCS
	table, err := cffconv.Table("CFFLargeCID", charstrings, [4]int16{0, 0, 600, 600}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	delete(f.Tables, "glyf")
	delete(f.Tables, "loca")
	f.Version = 0x4f54544f
	f.Tables["CFF "] = table
	maxp := []byte{0, 0, 0x50, 0, 0, 0}
	binary.BigEndian.PutUint16(maxp[4:], count)
	f.Tables["maxp"] = maxp
	binary.BigEndian.PutUint16(f.Tables["hhea"][34:], 1)
	hmtx := make([]byte, 4+2*(count-1))
	binary.BigEndian.PutUint16(hmtx, 600)
	f.Tables["hmtx"] = hmtx
	f.Tables["cmap"] = sfntio.UnicodeCmap(map[rune]uint16{'A': 1, ' ': 2, 'B': uint16(count - 1)})
	raw, err := f.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	out, removed, err := stripEmptyGlyphs(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != 'B' {
		t.Fatalf("removed = %q, want B", string(removed))
	}
	face, err := inventory.InspectFace(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := face.Chars['A']; !ok {
		t.Fatal("real CID CFF glyph was removed")
	}
	if _, ok := face.Chars['B']; ok {
		t.Fatal("blank CID CFF glyph stayed in cmap")
	}
	if _, ok := face.Chars[' ']; !ok {
		t.Fatal("space was removed")
	}
	if !faceDraws(faceFrom(t, raw), 'A') || faceDraws(faceFrom(t, raw), 'B') || !faceDraws(faceFrom(t, raw), ' ') {
		t.Fatal("faceDraws disagreed on CID CFF glyphs")
	}
}

func TestCFF2BlankCharstringIsEmpty(t *testing.T) {
	blank, err := cffconv.Encode(nil, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	drawn, err := cffconv.Encode(squarePath(), 600, false)
	if err != nil {
		t.Fatal(err)
	}
	// Drop endchar so the second program looks like a CFF2 charstring.
	drawn = drawn[:len(drawn)-1]
	blank = blank[:len(blank)-1]
	table := tinyCFF2(t, [][]byte{blank, drawn})
	ids := cffEmptyIDs(table, true)
	if !ids[0] || ids[1] {
		t.Fatalf("CFF2 empty map = %v", ids)
	}
}

func TestAppendSkipsBlankCFFGlyphs(t *testing.T) {
	inv, options := pipelineFixture(t)
	raw := cffOTF(t, []cffGlyph{
		{cp: '?', path: squarePath()},
		{cp: 'A', path: squarePath()},
		{cp: 0x9f98},
		{cp: 0x9f99, path: squarePath()},
	})
	path := options.FontPath + ".otf"
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	options.FontPath = path
	options.Languages = []string{"sc"}
	options.AtlasModes = map[string]string{"sc": "append"}
	if _, err := build(context.Background(), inv, &fakeOps{}, options, nil, (&fakeAtlas{}).generate); err != nil {
		t.Fatal(err)
	}
	files := zipContents(t, options.OutputZIP)
	_, payload, _, _ := savedResource(t, files, scArchive, 5)
	keys, err := atlas.GlyphKeys(payload)
	if err != nil {
		t.Fatal(err)
	}
	has := map[uint32]bool{}
	for _, cp := range keys {
		has[cp] = true
	}
	if has[0x9f98] {
		t.Fatal("append counted a blank CFF glyph")
	}
	if !has[0x9f99] {
		t.Fatalf("append missed the real CFF glyph: %U", keys)
	}
}

type cffGlyph struct {
	cp   rune
	path geometry.Path
}

func squarePath() geometry.Path {
	var path geometry.Path
	path.MoveTo(0, 0)
	path.LineTo(0, 600)
	path.LineTo(600, 600)
	path.LineTo(600, 0)
	path.Close()
	return path
}

func cffOTF(t *testing.T, glyphs []cffGlyph) []byte {
	t.Helper()
	base, err := syntheticFont("CFF Test", 400, 1000, []rune{'A'})
	if err != nil {
		t.Fatal(err)
	}
	font, err := sfntio.Parse(base, 0)
	if err != nil {
		t.Fatal(err)
	}
	charstrings := [][]byte{mustCharstring(t, nil)}
	mapping := map[rune]uint16{}
	for i, glyph := range glyphs {
		charstrings = append(charstrings, mustCharstring(t, glyph.path))
		mapping[glyph.cp] = uint16(i + 1)
	}
	table, err := cffconv.Table("CFFTest", charstrings, [4]int16{0, 0, 600, 600}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	delete(font.Tables, "glyf")
	delete(font.Tables, "loca")
	font.Version = 0x4f54544f
	font.Tables["CFF "] = table
	font.Tables["cmap"] = sfntio.UnicodeCmap(mapping)
	out, err := font.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustCharstring(t *testing.T, path geometry.Path) []byte {
	t.Helper()
	cs, err := cffconv.Encode(path, 600, false)
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

func faceFrom(t *testing.T, raw []byte) *inventory.Face {
	t.Helper()
	face, err := inventory.InspectFace(raw)
	if err != nil {
		t.Fatal(err)
	}
	return face
}

func tinyCFF2(t *testing.T, glyphs [][]byte) []byte {
	t.Helper()
	index := cffIndex(t, glyphs)
	top := []byte{29, 0, 0, 0, 0, 17}
	// header 5 + top 6 + empty global subrs 2
	off := 5 + len(top) + 2
	binary.BigEndian.PutUint32(top[1:], uint32(off))
	out := []byte{2, 0, 5, 0, byte(len(top))}
	out = append(out, top...)
	out = append(out, 0, 0)
	out = append(out, index...)
	if ids := cffEmptyIDs(out, true); ids == nil {
		t.Fatal("CFF2 table did not parse")
	}
	return out
}

func cffIndex(t *testing.T, objects [][]byte) []byte {
	t.Helper()
	n := len(objects)
	size := 1
	last := 1
	for _, o := range objects {
		last += len(o)
	}
	for last >= 1<<(8*size) {
		size++
	}
	out := make([]byte, 3+(n+1)*size)
	binary.BigEndian.PutUint16(out, uint16(n))
	out[2] = byte(size)
	offset := 1
	for i := 0; i <= n; i++ {
		for j := 0; j < size; j++ {
			out[3+i*size+j] = byte(offset >> uint(8*(size-1-j)))
		}
		if i < n {
			offset += len(objects[i])
		}
	}
	for _, o := range objects {
		out = append(out, o...)
	}
	return out
}
