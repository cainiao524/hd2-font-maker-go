package pipeline

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"math"
	"os"
	"slices"
	"testing"

	"hd2font/native/internal/atlas"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

func TestSCAppendKeepsLatinAndOriginalPixels(t *testing.T) {
	inv, options := pipelineFixture(t)
	options.FontPath = ""
	options.CompleteSC = true
	options.Languages = nil
	level := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i := range level.Pix {
		level.Pix[i] = byte(10 + i)
	}
	mips, err := atlas.TexturePixels(level)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range inv.Resources {
		if r.Archive == "09caa46bc556e38f" && r.Kind == "texture" {
			r.GPU = mips
			r.Entry.GPUSize = uint32(len(mips))
			r.MissingParts = nil
		}
	}
	report, err := build(context.Background(), inv, &fakeOps{}, options, nil, (&fakeAtlas{}).generate)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.SCTables) == 0 || report.SCTables[0].Mode != "append" || report.SCTables[0].AddedGlyphs == 0 {
		t.Fatalf("append report = %+v", report.SCTables)
	}
	files := zipContents(t, report.Output)
	for _, archive := range []string{"0de4b81e19a79aa8", "41c8eff8188e4862"} {
		if _, ok := files["Fonts/"+archive+".patch_0"]; ok {
			t.Errorf("append-only emitted Latin/Cyrillic archive %s", archive)
		}
	}
	_, payload, _, gpu := savedResource(t, files, "09caa46bc556e38f", 6)
	if len(gpu) < len(level.Pix) || !bytes.Equal(gpu[:len(level.Pix)], level.Pix) {
		t.Fatal("original SC pixels were not kept")
	}
	w, h, ok := atlas.TextureSize(payload)
	if !ok || w != 2 || h <= 2 {
		t.Fatalf("texture size = %dx%d", w, h)
	}
	_, table, _, _ := savedResource(t, files, "09caa46bc556e38f", 5)
	keys, err := atlas.GlyphKeys(table)
	if err != nil {
		t.Fatal(err)
	}
	if keys[0] != 0 || keys[1] != '?' || !slices.Contains(keys, 0x4e09) {
		t.Fatalf("keys = %v", keys)
	}
}

func TestSCCustomFontRepaintsAtlas(t *testing.T) {
	inv, options := pipelineFixture(t)
	options.Languages = []string{"sc"}
	options.CompleteSC = true
	options.SCCoverage = "gb2312"
	gen := &fakeAtlas{}
	report, err := build(context.Background(), inv, &fakeOps{}, options, nil, gen.generate)
	if err != nil {
		t.Fatal(err)
	}
	var customDrew bool
	for _, sources := range gen.calls {
		if len(sources) == 0 || !sources[0].Custom {
			continue
		}
		if slices.Contains(sources[0].Charset, 0x4e2d) {
			customDrew = true
		}
	}
	if !customDrew {
		t.Fatal("SC atlas did not draw U+4E2D from the custom font")
	}
	var fell bool
	for _, row := range report.SCTables {
		if row.Mode != "custom" {
			t.Fatalf("mode = %s", row.Mode)
		}
		for _, cp := range row.Fallbacks {
			if cp == "U+4E09" {
				fell = true
			}
		}
	}
	if !fell {
		t.Fatalf("Ying Hei fallback was not listed: %+v", report.SCTables)
	}
	files := zipContents(t, report.Output)
	for _, archive := range []string{"0de4b81e19a79aa8", "41c8eff8188e4862"} {
		if _, ok := files["Fonts/"+archive+".patch_0"]; ok {
			t.Errorf("SC custom build emitted %s", archive)
		}
	}
	_, _, _, gpu := savedResource(t, files, "09caa46bc556e38f", 6)
	vanilla := []byte{9, 31, 240, 0}
	if len(gpu) < 4 || !bytes.Equal(gpu[:4], vanilla) {
		t.Fatalf("SC pixels = %v, want the custom generator output", gpu[:min(8, len(gpu))])
	}
}

func TestAtlasExtraKeysRequireLatinSelection(t *testing.T) {
	chinese := []uint32{0x4e2d, 0x570b}
	if got := atlasExtraKeys("latin", chinese, false); len(got) != 0 {
		t.Fatalf("unselected Latin received Chinese keys %v", got)
	}
	if got := atlasExtraKeys("jp", chinese, true); len(got) != 0 {
		t.Fatalf("Japanese received Chinese keys %v", got)
	}
	if got := atlasExtraKeys("sc", chinese, false); len(got) != 2 || got[0] != 0x4e2d {
		t.Fatalf("SC keys = %v", got)
	}
	if got := atlasExtraKeys("latin", chinese, true); len(got) != 2 {
		t.Fatalf("selected Latin keys = %v", got)
	}
}

func TestFullwidthPunctuationUsesGameGlyph(t *testing.T) {
	custom := &inventory.Face{
		Name: "CJK User", Digest: "custom", UnitsPerEm: 1000,
		Chars:    map[rune]struct{}{'?': {}, 'A': {}, 0x2014: {}, 0x2018: {}},
		Advances: map[rune]uint16{'?': 500, 'A': 500, 0x2014: 1000, 0x2018: 280},
	}
	game := &inventory.Face{
		Name: "Noto Sans Synthetic", Digest: "game", UnitsPerEm: 1000, Group: "latin",
		Chars:    map[rune]struct{}{'?': {}, 'A': {}, 0x2014: {}, 0x2018: {}},
		Advances: map[rune]uint16{'?': 400, 'A': 450, 0x2014: 500, 0x2018: 250},
	}
	keys := []uint32{'?', 'A', 0x2014, 0x2018}
	sources := preferGamePunctuation(effectiveSources(custom, []*inventory.Face{game}, keys), []*inventory.Face{game}, userFaces(custom, nil))
	owner := map[rune]string{}
	for _, source := range sources {
		for _, cp := range source.chars {
			owner[cp] = source.face.Digest
		}
	}
	if owner[0x2014] != "game" {
		t.Fatalf("fullwidth em dash stayed with %s", owner[0x2014])
	}
	if owner[0x2018] != "custom" {
		t.Fatalf("proportional quote moved to %s", owner[0x2018])
	}
	if owner['A'] != "custom" {
		t.Fatalf("letter moved to %s", owner['A'])
	}

	// A fullwidth mark the game does not have stays with the user font.
	delete(game.Chars, 0x2014)
	sources = preferGamePunctuation(effectiveSources(custom, []*inventory.Face{game}, keys), []*inventory.Face{game}, userFaces(custom, nil))
	owner = map[rune]string{}
	for _, source := range sources {
		for _, cp := range source.chars {
			owner[cp] = source.face.Digest
		}
	}
	if owner[0x2014] != "custom" {
		t.Fatalf("missing game glyph moved em dash to %s", owner[0x2014])
	}
}

func TestNBSPAdvanceFollowsUserSpace(t *testing.T) {
	user := &inventory.Face{UnitsPerEm: 1000, Advances: map[rune]uint16{' ': 300}}
	glyphs := map[rune]atlas.Glyph{0x00A0: {Unicode: 0x00A0, Advance: 1}, ' ': {Unicode: ' ', Advance: 0.25}}
	applyUserSpaceToNBSP(glyphs, user)
	if math.Abs(glyphs[0x00A0].Advance-0.3) > 1e-9 {
		t.Fatalf("nbsp advance = %g, want 0.3 em", glyphs[0x00A0].Advance)
	}
	if glyphs[' '].Advance != 0.25 {
		t.Fatal("space glyph was rewritten")
	}
}

func TestBuildWritesNBSPAsUserSpace(t *testing.T) {
	inv, options := pipelineFixture(t)
	options.Languages = []string{"latin"}
	raw, err := syntheticFont("Synthetic Pixel", 400, 1000, []rune{'?', 'A', ' ', 0x4e2d, 0x4e8c, 0x1f600, 0x2014})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := sfntio.Parse(raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	spaced, err := inventory.InspectFace(raw)
	if err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint16(parsed.Tables["hmtx"][4*int(spaced.Cmap[' ']):], 300)
	binary.BigEndian.PutUint16(parsed.Tables["hmtx"][4*int(spaced.Cmap[0x2014]):], 1000)
	raw, err = parsed.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(options.FontPath, raw, 0600); err != nil {
		t.Fatal(err)
	}

	old := inv.Groups["latin"][0]
	updated := faceFixture(t, "Noto Sans Synthetic Bold", 700, '?', 'A', 'B', 'Z', 0x00A0, 0x2014)
	replaceInventoryFace(inv, old, updated)
	for _, r := range inv.Resources {
		if r.Kind == "font" && (r.Archive == "0de4b81e19a79aa8" || r.Archive == "41c8eff8188e4862") {
			r.Payload = bakedFixture([]uint32{0, '?', 'A', 'B', 0x00A0, 0x2014})
			r.Entry.MainSize = uint32(len(r.Payload))
		}
	}

	generator := &fakeAtlas{}
	wrapped := func(ctx context.Context, sources []atlas.Source, opts atlas.Options) (*atlas.Result, error) {
		result, err := generator.generate(ctx, sources, opts)
		if err != nil {
			return nil, err
		}
		if glyph, ok := result.Glyphs[0x00A0]; ok {
			glyph.Advance = 1
			result.Glyphs[0x00A0] = glyph
		}
		return result, nil
	}
	if _, err = build(context.Background(), inv, &fakeOps{}, options, nil, wrapped); err != nil {
		t.Fatal(err)
	}
	var sawDash bool
	for _, sources := range generator.calls {
		for _, source := range sources {
			for _, cp := range source.Charset {
				if cp != 0x2014 {
					continue
				}
				sawDash = true
				if source.Custom || source.Name == "Synthetic Pixel" {
					t.Fatalf("fullwidth em dash came from %q custom=%v", source.Name, source.Custom)
				}
			}
		}
	}
	if !sawDash {
		t.Fatal("Latin atlas did not request U+2014")
	}
	files := zipContents(t, options.OutputZIP)
	_, payload, _, _ := savedResource(t, files, "0de4b81e19a79aa8", 5)
	keys, err := atlas.GlyphKeys(payload)
	if err != nil {
		t.Fatal(err)
	}
	index := -1
	for i, cp := range keys {
		if cp == 0x00A0 {
			index = i
		}
	}
	if index < 0 {
		t.Fatal("Latin atlas lost U+00A0")
	}
	advance := readGlyphAdvance(payload, len(keys), index)
	if math.Abs(advance-9.6) > 0.02 {
		t.Fatalf("U+00A0 advance = %g px, want 9.6", advance)
	}
	for _, archive := range []string{"09caa46bc556e38f", "c0b7644cc5c4aaa8"} {
		if _, ok := files["Fonts/"+archive+".patch_0"]; ok {
			t.Errorf("Latin-only emitted %s", archive)
		}
	}
}

func replaceInventoryFace(inv *inventory.Inventory, old, updated *inventory.Face) {
	delete(inv.Faces, old.Digest)
	inv.Faces[updated.Digest] = updated
	for i, digest := range inv.FaceOrder {
		if digest == old.Digest {
			inv.FaceOrder[i] = updated.Digest
		}
	}
	for group, faces := range inv.Groups {
		for i, face := range faces {
			if face == old {
				inv.Groups[group][i] = updated
			}
		}
	}
	for _, resource := range inv.Resources {
		for i, face := range resource.Faces {
			if face == old {
				resource.Faces[i] = updated
			}
		}
		if resource.Kind == "ttf" && len(resource.Faces) == 1 && resource.Faces[0] == updated {
			resource.Payload = wrappedFont(updated)
			resource.Entry.MainSize = uint32(len(resource.Payload))
		}
	}
}

func readGlyphAdvance(payload []byte, count, index int) float64 {
	bits := binary.LittleEndian.Uint32(payload[88+4*count+28*index+24:])
	return float64(math.Float32frombits(bits))
}
