package atlas

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"testing"
)

func TestKnownOriginalWidths(t *testing.T) {
	if w, ok := OriginalWidth("41c8eff8188e4862"); !ok || w != 1024 {
		t.Fatalf("latin width = %d", w)
	}
	if w, ok := OriginalWidth("0de4b81e19a79aa8"); !ok || w != 512 {
		t.Fatalf("cyrillic width = %d", w)
	}
	for _, id := range []string{"09caa46bc556e38f", "c0b7644cc5c4aaa8", "f7b9c03fff72ffd3", "9212d7034dc5d55a"} {
		if w, ok := OriginalWidth(id); !ok || w != 2048 {
			t.Fatalf("%s width = %d", id, w)
		}
	}
}

func TestAppendKeepsOriginalRecordsAndPixels(t *testing.T) {
	keys := []uint32{0, '?', 'A', 0x4e2d}
	original := tableFixture(keys, 1)
	putFloat(original, 12, 40)
	putFloat(original, 40, 9)
	origW, origH := 8, 4
	level := image.NewNRGBA(image.Rect(0, 0, origW, origH))
	for i := range level.Pix {
		level.Pix[i] = byte(i)
	}
	mips, err := TexturePixels(level)
	if err != nil {
		t.Fatal(err)
	}
	strip := image.NewNRGBA(image.Rect(0, 0, origW, 4))
	for i := range strip.Pix {
		strip.Pix[i] = 200
	}
	glyph := Glyph{Unicode: 0x4e00, Advance: 0.5, AtlasBounds: &Bounds{Left: 2, Top: 1, Right: 5, Bottom: 3}, PlaneBounds: &Bounds{Left: 0, Top: 0.5, Right: 0.5, Bottom: 0}}
	glyphs := map[rune]Glyph{glyph.Unicode: glyph}
	ShiftY(glyphs, origH)
	combined, err := AppendImage(level, strip)
	if err != nil {
		t.Fatal(err)
	}
	if combined.Bounds().Dx() != origW || combined.Bounds().Dy() != origH+4 {
		t.Fatalf("sheet = %v", combined.Bounds())
	}
	for i := 0; i < origW*origH*4; i++ {
		if combined.Pix[i] != level.Pix[i] {
			t.Fatal("original level 0 changed")
		}
	}
	outMips, err := AppendMips(mips, origW, origH, combined)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(outMips[:len(level.Pix)], level.Pix) {
		t.Fatal("mip 0 prefix changed")
	}
	// Every original mip level is a prefix of the new level with the same index.
	origLevels := splitMips(mips, origW, origH)
	pos := 0
	for levelIndex, orig := range origLevels {
		nw, nh := levelSize(origW, combined.Bounds().Dy(), levelIndex)
		if pos+len(orig) > len(outMips) || !bytes.Equal(outMips[pos:pos+len(orig)], orig) {
			t.Fatalf("original mip %d is not a byte-identical prefix", levelIndex)
		}
		pos += nw * nh * 4
	}
	table, err := AppendGlyphTable(original, origW, combined.Bounds().Dy(), glyphs, []uint32{0x4e00, 'A'})
	if err != nil {
		t.Fatal(err)
	}
	got, err := GlyphKeys(table)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(keys)+1 || got[len(got)-1] != 0x4e00 {
		t.Fatalf("keys = %v", got)
	}
	for i, cp := range keys {
		if got[i] != cp {
			t.Fatal("original key order changed")
		}
	}
	// Original metric block, header line height and default glyph stay put.
	if readFloat(table, 12) != 40 || readFloat(table, 40) != 9 {
		t.Fatal("header line height or default glyph changed")
	}
	oldMetrics := original[88+4*len(keys) : 88+32*len(keys)]
	if !bytes.Equal(table[88+4*len(got):88+4*len(got)+len(oldMetrics)], oldMetrics) {
		t.Fatal("original glyph metrics changed")
	}
	if readFloat(table, 24) == readFloat(original, 24) {
		t.Fatal("1/height was not updated for the taller sheet")
	}
	// The appended glyph's advance is the source advance, and it sits below the original sheet.
	advanceAt := 88 + 4*len(got) + 28*len(keys) + 24
	if math.Abs(readFloat(table, advanceAt)-16) > 0.01 {
		t.Fatalf("appended advance = %g", readFloat(table, advanceAt))
	}
	if readFloat(table, advanceAt-20) < float64(origH) {
		t.Fatal("appended glyph is not below the original sheet")
	}
}

func TestBoldOffsetAndComparison(t *testing.T) {
	if BoldOffset(0.4, 0.4) != 0 || BoldOffset(0.2, 0.5) != 0 {
		t.Fatal("already-heavy source should not grow")
	}
	if got := BoldOffset(0.5, 0.2); got <= 0 || got > 3 {
		t.Fatalf("offset = %g", got)
	}
	thick := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	thin := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < len(thick.Pix); i += 4 {
		thick.Pix[i], thick.Pix[i+1], thick.Pix[i+2] = 220, 220, 220
		thin.Pix[i], thin.Pix[i+1], thin.Pix[i+2] = 40, 40, 40
	}
	box := []Bounds{{Left: 1, Top: 1, Right: 7, Bottom: 7}}
	orig, src := InkFraction(thick, box), InkFraction(thin, box)
	if orig <= src {
		t.Fatalf("ink orig=%g src=%g", orig, src)
	}
	img := ComparisonSheet(thick, thin, box[0], box[0])
	writePNG(t, "/opt/cursor/artifacts/sc-bold-weight-comparison.png", img)
	original := image.NewNRGBA(image.Rect(0, 0, 48, 24))
	appended := image.NewNRGBA(image.Rect(0, 0, 48, 24))
	custom := image.NewNRGBA(image.Rect(0, 0, 48, 24))
	for i := 0; i < len(original.Pix); i += 4 {
		original.Pix[i], original.Pix[i+1], original.Pix[i+2], original.Pix[i+3] = 30, 30, 30, 255
		appended.Pix[i], appended.Pix[i+1], appended.Pix[i+2], appended.Pix[i+3] = 30, 30, 30, 255
		custom.Pix[i], custom.Pix[i+1], custom.Pix[i+2], custom.Pix[i+3] = 220, 180, 40, 255
	}
	for y := 4; y < 20; y++ {
		for x := 16; x < 32; x++ {
			appended.Pix[y*appended.Stride+x*4+1] = 210
		}
	}
	full := ComparisonSheet(original, appended, Bounds{Right: 48, Bottom: 24}, Bounds{Right: 48, Bottom: 24})
	writePNG(t, "/opt/cursor/artifacts/sc-append-mode-comparison.png", full)
	redraw := ComparisonSheet(original, custom, Bounds{Right: 48, Bottom: 24}, Bounds{Right: 48, Bottom: 24})
	writePNG(t, "/opt/cursor/artifacts/sc-custom-mode-comparison.png", redraw)
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("/opt/cursor/artifacts", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestGlyphsDoNotTouchEdges(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	g := Glyph{AtlasBounds: &Bounds{Left: float64(OuterPadding), Top: float64(OuterPadding), Right: 32 - float64(OuterPadding), Bottom: 16 - float64(OuterPadding)}}
	if err := glyphTouchesEdge(img, g); err != nil {
		t.Fatal(err)
	}
	g.AtlasBounds.Right = 32
	if err := glyphTouchesEdge(img, g); err == nil {
		t.Fatal("accepted a glyph on the right edge")
	}
}

func glyphTouchesEdge(img *image.NRGBA, g Glyph) error {
	if g.AtlasBounds == nil {
		return nil
	}
	b := g.AtlasBounds
	w, h := float64(img.Bounds().Dx()), float64(img.Bounds().Dy())
	if b.Left < float64(OuterPadding)-0.01 || b.Top < float64(OuterPadding)-0.01 || b.Right > w-float64(OuterPadding)+0.01 || b.Bottom > h-float64(OuterPadding)+0.01 {
		return errString("glyph touches an edge")
	}
	return nil
}
