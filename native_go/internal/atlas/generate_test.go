package atlas

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestSourcePriorityAndRequiredKeys(t *testing.T) {
	sources := []Source{
		{FontPath: "prepared-custom.ttf", Charset: []rune{0, 'A', '?', 'A'}, Custom: true},
		{FontPath: "prepared-fallback.otf", Charset: []rune{'A', 'B', 0x570b}},
	}
	selected, missing, err := selectSources(sources, []rune{0, 'A', 'B', 0x9999})
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 2 || !reflect.DeepEqual(selected[0].Charset, []rune{'?', 'A'}) || !reflect.DeepEqual(selected[1].Charset, []rune{'B'}) || !reflect.DeepEqual(missing, []rune{0x9999}) {
		t.Fatalf("selected=%v missing=%v", selected, missing)
	}
	if len(sources[0].Charset) != 4 {
		t.Fatal("mutated sources")
	}
	all, missing, err := selectSources(sources, nil)
	if err != nil || len(missing) != 0 || !reflect.DeepEqual(all[1].Charset, []rune{'B', 0x570b}) {
		t.Fatal("nil keys did not use source union")
	}
	if _, _, err := selectSources(sources, []rune{-1}); err == nil {
		t.Fatal("accepted invalid rune")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Generate(ctx, sources, Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation=%v", err)
	}
}

func TestDecodeResult(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	copy(img.Pix, []byte{230, 40, 10, 0, 90, 80, 70, 127})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	metadata := []byte(`{"atlas":{"type":"mtsdf","yOrigin":"top","size":32,"distanceRange":8,"width":2,"height":1},"variants":[{"glyphs":[{"unicode":63,"advance":0.5}]},{"glyphs":[{"unicode":65,"advance":1}]}]}`)
	result, err := decodeResult(encoded.Bytes(), metadata, map[rune]bool{'?': true, 'A': true})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(result.Pixels, img.Pix) || len(result.Glyphs) != 2 {
		t.Fatal("lost straight PNG channels or variant glyphs")
	}
	for name, bad := range map[string][]byte{
		"wrong type":       bytes.Replace(metadata, []byte("mtsdf"), []byte("msdf"), 1),
		"wrong origin":     bytes.Replace(metadata, []byte("top"), []byte("bottom"), 1),
		"wrong size":       bytes.Replace(metadata, []byte(`"size":32`), []byte(`"size":16`), 1),
		"wrong range":      bytes.Replace(metadata, []byte(`"distanceRange":8`), []byte(`"distanceRange":4`), 1),
		"wrong dimensions": bytes.Replace(metadata, []byte(`"width":2`), []byte(`"width":3`), 1),
		"no default":       bytes.Replace(metadata, []byte(`"unicode":63`), []byte(`"unicode":66`), 1),
		"bad JSON":         []byte("{"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := decodeResult(encoded.Bytes(), bad, nil); err == nil {
				t.Fatal("accepted invalid output")
			}
		})
	}
	if _, err := decodeResult(encoded.Bytes(), metadata, map[rune]bool{'B': true}); err == nil {
		t.Fatal("accepted missing supported glyph")
	}
	if _, err := decodeResult([]byte("not PNG"), metadata, nil); err == nil {
		t.Fatal("accepted corrupt PNG")
	}
}

func TestNativeGenerate(t *testing.T) {
	helper := os.Getenv("HD2_MSDF_ATLAS_GEN")
	if helper == "" {
		if runtime.GOOS != "windows" {
			t.Skip("bundled generator is Windows-only; set HD2_MSDF_ATLAS_GEN to a native build")
		}
		helper = filepath.Join("..", "..", "..", "vendor", "msdf-atlas-gen", "msdf-atlas-gen.exe")
	}
	helper, err := filepath.Abs(helper)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(helper); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	customPath := filepath.Join(root, "prepared custom.ttf")
	fallbackPath := filepath.Join(root, "prepared fallback.ttf")
	if err := os.WriteFile(customPath, syntheticTTF([]rune{'?', 'A'}, 600), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fallbackPath, syntheticTTF([]rune{'A', 'B'}, 800), 0600); err != nil {
		t.Fatal(err)
	}
	sources := []Source{{FontPath: customPath, Charset: []rune{'?', 'A'}, Name: "Synthetic Custom", Custom: true}, {FontPath: fallbackPath, Charset: []rune{'A', 'B'}, Name: "Synthetic Fallback"}}
	work := filepath.Join(root, "work")
	opts := Options{Executable: helper, WorkDir: work, Threads: 1, Keys: []rune{0, 'A', 'B', 0x9999}}
	progressCalls := 0
	opts.Progress = func(s string) {
		if s == "" {
			t.Error("empty progress")
		}
		progressCalls++
	}
	a, err := Generate(context.Background(), sources, opts)
	if err != nil {
		t.Fatal(err)
	}
	if progressCalls != 1 {
		t.Errorf("progress callbacks=%d", progressCalls)
	}
	if len(a.Glyphs) != 3 || len(a.PNG) == 0 || len(a.Pixels) == 0 {
		t.Fatal("missing generation output")
	}
	if _, ok := a.Glyphs[0]; ok {
		t.Fatal("sentinel sent to generator")
	}
	if math.Abs(a.Glyphs['A'].Advance-0.6) > 1e-9 || math.Abs(a.Glyphs['B'].Advance-0.8) > 1e-9 {
		t.Fatalf("wrong font selection: %v", a.Glyphs)
	}
	if !reflect.DeepEqual(a.Report.DefaultGlyphCharacters, []string{"U+9999"}) || len(a.Report.Sources) != 2 || a.Report.Sources[1].Characters != 1 {
		t.Fatalf("report=%+v", a.Report)
	}
	for _, size := range []int{a.Image.Rect.Dx(), a.Image.Rect.Dy()} {
		if size < 1 || size&(size-1) != 0 {
			t.Fatal("atlas dimensions are not powers of two")
		}
	}
	var metadata map[string]any
	if err := json.Unmarshal(a.Metadata, &metadata); err != nil {
		t.Fatal(err)
	}
	checkKerning(t, metadata, a.Kerning)
	baked, err := ReplaceGlyphTableWithKerning(tableFixture([]uint32{'?', 'A', 'B'}, 0), a.Image.Bounds().Dx(), a.Image.Bounds().Dy(), a.Glyphs, a.Kerning)
	if err != nil {
		t.Fatal(err)
	}
	kernAt := 88 + 32*3
	if binary.LittleEndian.Uint32(baked[76:]) == 0 {
		t.Fatal("baked table dropped the kerning pair")
	}
	if got := readFloat(baked, kernAt+8); math.Abs(got-(-1.6)) > 1e-3 {
		t.Fatalf("baked kern advance = %g px, want -1.6", got)
	}
	entries, err := os.ReadDir(work)
	if (err != nil && !os.IsNotExist(err)) || len(entries) != 0 {
		t.Fatalf("temporary atlas files retained: %v %v", entries, err)
	}
	opts.Threads = 2
	b, err := Generate(context.Background(), sources, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Pixels, b.Pixels) || !reflect.DeepEqual(a.Glyphs, b.Glyphs) || !reflect.DeepEqual(a.Kerning, b.Kerning) {
		t.Fatal("thread count changed output")
	}
	// A single source uses the generator's non-variant JSON shape.
	opts.Keys = []rune{'A'}
	if single, err := Generate(context.Background(), sources[:1], opts); err != nil || len(single.Glyphs) != 2 {
		t.Fatalf("single source: %v", err)
	}
	// Claiming a glyph that the prepared font lacks must not silently substitute.
	badSources := []Source{{FontPath: customPath, Charset: []rune{'?', 'X'}}}
	opts.Keys = []rune{'X'}
	if _, err := Generate(context.Background(), badSources, opts); err == nil {
		t.Fatal("accepted unsupported declared glyph")
	}
	badSources[0].FontPath = filepath.Join(root, "missing.ttf")
	if _, err := Generate(context.Background(), badSources, opts); err == nil {
		t.Fatal("accepted failed native process")
	}
}

func checkKerning(t *testing.T, metadata map[string]any, pairs []Kerning) {
	t.Helper()
	// Multi-font output nests kerning under variants. A single font puts it
	// at the top level. Either place is the generator's pair list.
	if !kerningPresent(metadata) {
		encoded, _ := json.Marshal(metadata)
		t.Fatalf("generator omitted kerning: %s", encoded)
	}
	var found bool
	for _, pair := range pairs {
		// syntheticTTF kerns glyph 1 ('?') with glyph 2 ('A') by -50/1000 em.
		if pair.Left == '?' && pair.Right == 'A' {
			found = true
			if math.Abs(pair.Advance-(-0.05)) > 1e-4 {
				t.Fatalf("kern advance = %g em, want -0.05", pair.Advance)
			}
		}
	}
	if !found {
		t.Fatalf("missing ?/A kerning pair: %+v", pairs)
	}
}

func kerningPresent(v any) bool {
	switch node := v.(type) {
	case map[string]any:
		if entries, ok := node["kerning"].([]any); ok && len(entries) > 0 {
			return true
		}
		for _, child := range node {
			if kerningPresent(child) {
				return true
			}
		}
	case []any:
		for _, child := range node {
			if kerningPresent(child) {
				return true
			}
		}
	}
	return false
}

func TestFixedWidthGrowsHeightOnly(t *testing.T) {
	helper := os.Getenv("HD2_MSDF_ATLAS_GEN")
	if helper == "" {
		if runtime.GOOS != "windows" {
			t.Skip("bundled generator is Windows-only; set HD2_MSDF_ATLAS_GEN to a native build")
		}
		helper = filepath.Join("..", "..", "..", "vendor", "msdf-atlas-gen", "msdf-atlas-gen.exe")
	}
	helper, err := filepath.Abs(helper)
	if err != nil {
		t.Fatal(err)
	}
	chars := []rune{'?'}
	for cp := rune('A'); cp <= 'Z'; cp++ {
		chars = append(chars, cp)
	}
	root := t.TempDir()
	font := filepath.Join(root, "wide.ttf")
	if err := os.WriteFile(font, syntheticTTF(chars, 700), 0600); err != nil {
		t.Fatal(err)
	}
	opts := Options{Executable: helper, WorkDir: filepath.Join(root, "work"), Threads: 1, Keys: chars, Width: 64, Height: 32}
	got, err := Generate(context.Background(), []Source{{FontPath: font, Charset: chars, Name: "wide"}}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if got.Image.Bounds().Dx() != 64 {
		t.Fatalf("width = %d, want the original 64", got.Image.Bounds().Dx())
	}
	if got.Image.Bounds().Dy() <= 32 {
		t.Fatalf("height = %d, want growth past the original 32", got.Image.Bounds().Dy())
	}
	assertGlyphSpacing(t, got)
}

func TestTallerHeightsPreserveArea(t *testing.T) {
	got := tallerHeights(4096, 2048, MaxAtlasWidth)
	if len(got) == 0 || got[0] != 4096 {
		t.Fatalf("heights = %v, want to start at 4096", got)
	}
	if tallerHeights(128, 64, 64)[0] < 128 {
		t.Fatal("halving the width did not grow the height")
	}
}

func TestAtlasWidthCapAndPadding(t *testing.T) {
	helper := os.Getenv("HD2_MSDF_ATLAS_GEN")
	if helper == "" {
		if runtime.GOOS != "windows" {
			t.Skip("bundled generator is Windows-only; set HD2_MSDF_ATLAS_GEN to a native build")
		}
		helper = filepath.Join("..", "..", "..", "vendor", "msdf-atlas-gen", "msdf-atlas-gen.exe")
	}
	helper, err := filepath.Abs(helper)
	if err != nil {
		t.Fatal(err)
	}
	chars := []rune{'?'}
	for cp := rune('A'); cp <= 'Z'; cp++ {
		chars = append(chars, cp)
	}
	root := t.TempDir()
	font := filepath.Join(root, "wide.ttf")
	if err := os.WriteFile(font, syntheticTTF(chars, 700), 0600); err != nil {
		t.Fatal(err)
	}
	opts := Options{Executable: helper, WorkDir: filepath.Join(root, "work"), Threads: 1, Keys: chars}
	natural, err := Generate(context.Background(), []Source{{FontPath: font, Charset: chars, Name: "wide"}}, opts)
	if err != nil {
		t.Fatal(err)
	}
	width := natural.Image.Bounds().Dx()
	if width > MaxAtlasWidth {
		t.Fatalf("default atlas is %d px wide", width)
	}
	assertGlyphSpacing(t, natural)
	capWidth := width / 2
	if capWidth < 16 {
		t.Fatal("fixture never grew wide enough to prove the cap")
	}
	opts.MaxWidth = capWidth
	capped, err := Generate(context.Background(), []Source{{FontPath: font, Charset: chars, Name: "wide"}}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if capped.Image.Bounds().Dx() > capWidth {
		t.Fatalf("capped width = %d, limit %d", capped.Image.Bounds().Dx(), capWidth)
	}
	if capped.Image.Bounds().Dy() < natural.Image.Bounds().Dy() {
		t.Fatalf("height shrank from %d to %d", natural.Image.Bounds().Dy(), capped.Image.Bounds().Dy())
	}
	assertGlyphSpacing(t, capped)
}

func assertGlyphSpacing(t *testing.T, result *Result) {
	t.Helper()
	w := float64(result.Image.Bounds().Dx())
	h := float64(result.Image.Bounds().Dy())
	var boxes []Bounds
	for _, glyph := range result.Glyphs {
		if glyph.AtlasBounds == nil {
			continue
		}
		box := *glyph.AtlasBounds
		if box.Left < float64(OuterPadding)-0.01 || box.Top < float64(OuterPadding)-0.01 || box.Right > w-float64(OuterPadding)+0.01 || box.Bottom > h-float64(OuterPadding)+0.01 {
			t.Fatalf("U+%04X bounds %+v touch the %.0fx%.0f edge", glyph.Unicode, box, w, h)
		}
		boxes = append(boxes, box)
	}
	if len(boxes) < 2 {
		t.Fatal("not enough placed glyphs to measure padding")
	}
	for i := range boxes {
		for j := i + 1; j < len(boxes); j++ {
			if gap := boundsGap(boxes[i], boxes[j]); gap+0.01 < float64(GlyphPadding) {
				t.Fatalf("glyph gap %g px is under %d", gap, GlyphPadding)
			}
		}
	}
}

func boundsGap(a, b Bounds) float64 {
	var dx, dy float64
	switch {
	case a.Right <= b.Left:
		dx = b.Left - a.Right
	case b.Right <= a.Left:
		dx = a.Left - b.Right
	}
	switch {
	case a.Bottom <= b.Top:
		dy = b.Top - a.Bottom
	case b.Bottom <= a.Top:
		dy = a.Top - b.Bottom
	}
	switch {
	case dx > 0 && dy > 0:
		return math.Hypot(dx, dy)
	case dx > 0:
		return dx
	case dy > 0:
		return dy
	default:
		return 0
	}
}

func TestTailBuffer(t *testing.T) {
	var b tailBuffer
	if n, err := b.Write(bytes.Repeat([]byte{'a'}, 2000)); n != 2000 || err != nil {
		t.Fatal("incorrect write contract")
	}
	b.Write([]byte("last"))
	if len(b.data) != 1600 || !strings.HasSuffix(b.String(), "last") {
		t.Fatal("incorrect diagnostic tail")
	}
}

// syntheticTTF constructs rectangular glyphs entirely in Go. This fixture never
// reads an installed, personal, or shipped font and needs no Python tooling.
func syntheticTTF(chars []rune, advance uint16) []byte {
	chars = slices.Clone(chars)
	slices.Sort(chars)
	chars = slices.Compact(chars)
	n := len(chars) + 1
	u16 := func(b []byte, off int, v int) { binary.BigEndian.PutUint16(b[off:], uint16(v)) }
	u32 := func(b []byte, off int, v int) { binary.BigEndian.PutUint32(b[off:], uint32(v)) }
	head := make([]byte, 54)
	u32(head, 0, 0x00010000)
	u32(head, 4, 0x00010000)
	u32(head, 12, 0x5f0f3cf5)
	u16(head, 18, 1000)
	u16(head, 40, int(advance)-100)
	u16(head, 42, 700)
	u16(head, 46, 8)
	u16(head, 48, 2)
	u16(head, 50, 1)
	hhea := make([]byte, 36)
	u32(hhea, 0, 0x00010000)
	u16(hhea, 4, 800)
	u16(hhea, 6, -200)
	u16(hhea, 10, int(advance))
	u16(hhea, 16, int(advance)-100)
	u16(hhea, 18, 1)
	u16(hhea, 34, n)
	maxp := make([]byte, 32)
	u32(maxp, 0, 0x00010000)
	u16(maxp, 4, n)
	u16(maxp, 6, 4)
	u16(maxp, 8, 1)
	u16(maxp, 14, 1)
	hmtx, loca, glyf := make([]byte, 4*n), make([]byte, 4*(n+1)), make([]byte, 36*n)
	for i := 0; i < n; i++ {
		u16(hmtx, i*4, int(advance))
		u32(loca, i*4, 36*i)
		g := glyf[i*36:]
		u16(g, 0, 1)
		u16(g, 6, int(advance)-100)
		u16(g, 8, 700)
		u16(g, 10, 3)
		copy(g[14:18], []byte{1, 1, 1, 1})
		for j, d := range []int{0, 0, int(advance) - 100, 0, 0, 700, 0, -700} {
			u16(g, 18+2*j, d)
		}
	}
	u32(loca, n*4, 36*n)
	cmap := make([]byte, 12+16+12*len(chars))
	u16(cmap, 2, 1)
	u16(cmap, 4, 3)
	u16(cmap, 6, 10)
	u32(cmap, 8, 12)
	u16(cmap, 12, 12)
	u32(cmap, 16, len(cmap)-12)
	u32(cmap, 24, len(chars))
	for i, cp := range chars {
		u32(cmap, 28+12*i, int(cp))
		u32(cmap, 32+12*i, int(cp))
		u32(cmap, 36+12*i, i+1)
	}
	name := make([]byte, 6)
	u16(name, 4, 6)
	post := make([]byte, 32)
	u32(post, 0, 0x00030000)
	// A real kerning pair makes the no-kerning assertion meaningful.
	kern := make([]byte, 24)
	for off, value := range map[int]int{2: 1, 6: 20, 8: 1, 10: 1, 12: 6, 18: 1, 20: 2, 22: -50} {
		u16(kern, off, value)
	}
	tables := map[string][]byte{"head": head, "hhea": hhea, "maxp": maxp, "hmtx": hmtx, "loca": loca, "glyf": glyf, "cmap": cmap, "name": name, "post": post, "kern": kern}
	tags := make([]string, 0, len(tables))
	for tag := range tables {
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	out := make([]byte, 12+16*len(tags))
	u32(out, 0, 0x00010000)
	u16(out, 4, len(tags))
	u16(out, 6, 128)
	u16(out, 8, 3)
	u16(out, 10, 16*len(tags)-128)
	headOffset := 0
	for i, tag := range tags {
		data := tables[tag]
		padding := (4 - len(data)%4) % 4
		padded := append(bytes.Clone(data), make([]byte, padding)...)
		offset := len(out)
		copy(out[12+16*i:], tag)
		u32(out, 16+16*i, int(fontChecksum(padded)))
		u32(out, 20+16*i, offset)
		u32(out, 24+16*i, len(data))
		out = append(out, padded...)
		if tag == "head" {
			headOffset = offset
		}
	}
	binary.BigEndian.PutUint32(out[headOffset+8:], 0xb1b0afba-fontChecksum(out))
	return out
}

func fontChecksum(b []byte) uint32 {
	var sum uint32
	for i := 0; i+4 <= len(b); i += 4 {
		sum += binary.BigEndian.Uint32(b[i:])
	}
	return sum
}
