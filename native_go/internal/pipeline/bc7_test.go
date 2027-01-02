package pipeline

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"hd2font/native/internal/atlas"
	"hd2font/native/internal/fontcore"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

func TestBC7OffMatchesOriginalPatches(t *testing.T) {
	inv, opts := pipelineFixture(t)
	opts.Languages = []string{"sc", "latin"}
	if _, err := build(t.Context(), inv, &fakeOps{}, opts, nil, (&fakeAtlas{}).generate); err != nil {
		t.Fatal(err)
	}
	files := zipContents(t, opts.OutputZIP)
	// Hash every patch part in member name order, as built before BC7.
	sum := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if strings.HasPrefix(name, "Fonts/") {
			sum.Write(files[name])
		}
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != "bcb38bd785504a172468b14c13da2a04ca03993908ecc37f69726433fdaa2822" {
		t.Fatalf("default patches changed: %s", got)
	}
	if bytes.Contains(files["font-build-report.json"], []byte(`"format": "bc7"`)) {
		t.Fatal("unexpected BC7 report")
	}
}

func TestBC7SheetKeys(t *testing.T) {
	own := faceFrom(t, cffOTF(t, []cffGlyph{
		{cp: 'A', path: squarePath()}, {cp: ' '}, {cp: '空'}, {cp: '龍', path: squarePath()},
		{cp: 0xe001, path: squarePath()}, {cp: 0x200b, path: squarePath()}, {cp: 0x20000, path: squarePath()},
	}))
	sibling := faceFixture(t, "Sibling", 500, 'A', '林', 0x10000)
	other := faceFixture(t, "Other", 500, 'B', '林', '空', 0x1f600, 0xf0000)
	got, split := sheetKeys([]uint32{'A'}, []weightSource{{face: own}, {face: sibling}}, []weightSource{{face: other}})
	want := []uint32{'林', '龍', 0x10000, 0x20000, 'B', '空', 0x1f600}
	if split != 4 || !slices.Equal(got, want) {
		t.Fatalf("sheet order: %U, want %U", got, want)
	}
}

func TestBC7OnlyChangesFilledCJKCoverage(t *testing.T) {
	inv, opts := pipelineFixture(t)
	inv.Groups["ru"] = inv.Groups["latin"]
	opts.Languages = []string{"sc", "latin", "ru"}
	opts.Workers = 4
	opts.LatinChinese = true
	const own, borrowed = 0x20001, 0x1f600
	sc := opts.FontPath + ".sc.ttf"
	chars := append([]rune{'?', 'A', '中', borrowed}, cyrillic66()...)
	if err := os.WriteFile(opts.FontPath, faceFixture(t, "Main", 500, chars...).Data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sc, faceFixture(t, "Body", 500, '?', 'A', '中', own).Data, 0600); err != nil {
		t.Fatal(err)
	}
	opts.LangFonts = map[string]LangFont{"sc": {Path: sc}}
	var original map[string][]byte
	var priority []rune
	for _, tc := range []struct{ bc7, fill bool }{{false, true}, {true, true}, {true, false}} {
		opts.CompressAtlas = tc.bc7
		if !tc.fill {
			opts.FillLanguages = []string{}
		}
		fake := &fakeAtlas{}
		var sheet *atlas.Result
		generate := func(ctx context.Context, sources []atlas.Source, o atlas.Options) (*atlas.Result, error) {
			result, err := fake.generate(ctx, sources, o)
			if o.BC7 {
				sheet = result
			}
			if o.Width > 0 && o.MaxHeight == 0 {
				if !tc.bc7 {
					priority = slices.Clone(o.Optional)
				} else if tc.fill {
					want := append(slices.Clone(priority), own, borrowed)
					if !slices.Equal(o.Optional, want) {
						t.Errorf("priority %U, want %U", o.Optional, want)
					}
				}
			}
			return result, err
		}
		report, err := build(t.Context(), inv, &fakeOps{}, opts, nil, generate)
		if err != nil {
			t.Fatal(err)
		}
		files := zipContents(t, opts.OutputZIP)
		_, table, _, _ := savedResource(t, files, scArchive, 5)
		keys, err := atlas.GlyphKeys(table)
		if err != nil {
			t.Fatal(err)
		}
		for _, cp := range []uint32{own, borrowed} {
			if slices.Contains(keys, cp) != (tc.bc7 && tc.fill) {
				t.Fatalf("%+v: unexpected keys %U", tc, keys)
			}
		}
		if !tc.bc7 {
			original = files
			continue
		}
		if sheet == nil || sheet.Image.Pix != nil || sheet.Pixels != nil {
			t.Fatal("retained uncompressed pixels")
		}
		if report.Performance["atlas_workers"] != 2 {
			t.Fatal("worker limit not applied")
		}
		var saved Report
		if err := json.Unmarshal(files["font-build-report.json"], &saved); err != nil {
			t.Fatal(err)
		}
		for _, r := range saved.Atlases {
			if (r.Format == "bc7") != (r.Group == "sc") {
				t.Fatalf("wrong format for %s: %q", r.Group, r.Format)
			}
		}
		_, header, stream, gpu := savedResource(t, files, scArchive, 6)
		if binary.LittleEndian.Uint32(header[320:]) != 98 || len(stream) != 0 || len(gpu) != 32 {
			t.Fatal("expected a 2x2 BC7 sheet with both mips")
		}
		for _, archive := range []string{latinArchive, ruArchive, "0123456789abcdef"} {
			for _, suffix := range []string{"", ".stream", ".gpu_resources"} {
				name := "Fonts/" + archive + ".patch_0" + suffix
				if _, ok := files[name]; !ok || !bytes.Equal(files[name], original[name]) {
					t.Errorf("%s missing or changed", name)
				}
			}
		}
		_, before, _, _ := savedResource(t, original, scArchive, 4)
		_, after, _, _ := savedResource(t, files, scArchive, 4)
		if !bytes.Equal(before, after) {
			t.Fatal("BC7 changed the SC font file")
		}
	}
}

func TestBC7LendingBudget(t *testing.T) {
	inv, opts := pipelineFixture(t)
	const first, last = 0x20001, 0x20002
	own := faceFixture(t, "Body", 500, '?', '中')
	main := faceFixture(t, "Other", 500, first, last)
	ops := &fakeOps{}
	s := buildState{ctx: t.Context(), inv: inv, options: opts, ops: ops,
		sources:     []weightSource{{face: main, weight: 500}},
		langSources: map[string][]weightSource{"sc": {{face: own, weight: 500}}}}
	use := inventory.AtlasSelection{Archive: scArchive, Group: "sc", Template: inv.Groups["sc"][0]}
	// Leave room for one character from the slot and one from a lender.
	keys := make([]uint32, atlas.BC7LendLimit-2)
	for i := range keys {
		keys[i] = uint32(0x40000 + i)
	}
	keys[0] = '?'
	extra, pieces, err := s.extendSheet(use, keys, nil)
	if err != nil || !slices.Equal(extra, []uint32{'中', first}) || len(pieces) != 1 || !faceDraws(pieces[0], first) || faceDraws(pieces[0], last) {
		t.Fatalf("unexpected lending at capacity: %U, %d pieces, %v", extra, len(pieces), err)
	}
	extra, pieces, err = s.extendSheet(use, append(keys, 'A'), nil)
	if err != nil || !slices.Equal(extra, []uint32{'中'}) || len(pieces) != 0 || ops.subsets != 1 {
		t.Fatalf("prepared a lender with no space left: %U, %d pieces, %v", extra, len(pieces), err)
	}
}

func TestBC7RepeatedBatchKerning(t *testing.T) {
	const square = 0x25a1
	pair := atlas.Kerning{Left: '?', Right: square, Advance: -.125}
	table, err := atlas.ReplaceMatchingGlyphTable(bakedFixture([]uint32{'?', square}), 256, 64,
		map[rune]atlas.Glyph{'?': {Advance: .5}, square: {Advance: .5}}, []atlas.Kerning{pair, pair})
	if err != nil {
		t.Fatal(err)
	}
	if n := binary.LittleEndian.Uint32(table[76:]); n != 1 || len(table) != atlas.GlyphHeaderSize+2*32+12 {
		t.Fatalf("repeated default pair produced %d pairs, %d table bytes", n, len(table))
	}
}

// The lender defaults to a hairline. Its fitted advance marks the piece
// that reached FitToGame with the same capital sample as the runtime font.
type variableLenderOps struct{ fakeOps }

func (*variableLenderOps) FitToGame(_ context.Context, data, _ []byte) ([]byte, fontcore.Fit, error) {
	face, err := inventory.InspectFace(data)
	if err != nil {
		return nil, fontcore.Fit{}, err
	}
	if _, ok := face.Chars['H']; !ok {
		return data, fontcore.Fit{Letters: 1, Hanzi: 1}, nil
	}
	font, err := sfntio.Parse(data, 0)
	if err != nil {
		return nil, fontcore.Fit{}, err
	}
	for _, gid := range face.Cmap {
		binary.BigEndian.PutUint16(font.Tables["hmtx"][4*int(gid):], 375)
	}
	fitted, err := font.Bytes()
	return fitted, fontcore.Fit{Letters: .75}, err
}

// A slot's own font often has every common character, which leaves the lender
// only rare ones. They must still be scaled like the rest of its characters.
func TestBC7ScalesRareLentCharacters(t *testing.T) {
	inv, opts := pipelineFixture(t)
	const extra = 0x20002
	body := opts.FontPath + ".body.ttf"
	if err := os.WriteFile(body, faceFixture(t, "Body", 500, '?', 'A', 'H', '中').Data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(opts.FontPath, faceFixture(t, "Lender", 500, '?', 'H', extra).Data, 0600); err != nil {
		t.Fatal(err)
	}
	opts.LangFonts = map[string]LangFont{"sc": {Path: body}}
	opts.CompressAtlas = true
	fake, found := &fakeAtlas{}, false
	render := func(ctx context.Context, sources []atlas.Source, o atlas.Options) (*atlas.Result, error) {
		for _, src := range sources {
			if !slices.Contains(src.Charset, extra) {
				continue
			}
			found = true
			data, err := os.ReadFile(src.FontPath)
			if err != nil {
				return nil, err
			}
			face, err := inventory.InspectFace(data)
			if err != nil {
				return nil, err
			}
			if face.Advances[extra] != 375 {
				t.Errorf("rare character was not scaled: advance %d", face.Advances[extra])
			}
			if slices.Contains(src.Charset, 'H') {
				t.Error("a sizing sample replaced the slot's own character")
			}
		}
		return fake.generate(ctx, sources, o)
	}
	if _, err := build(t.Context(), inv, &variableLenderOps{}, opts, nil, render); err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("the rare character was not lent")
	}
}

func TestBC7RetainsFittedLender(t *testing.T) {
	inv, opts := pipelineFixture(t)
	const everyday, extra = '弹', 0x20002
	body := opts.FontPath + ".body.ttf"
	if err := os.WriteFile(body, faceFixture(t, "Body", 500, '?', 'A', '中').Data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(opts.FontPath, faceFixture(t, "Lender", 100, '?', 'H', everyday, extra).Data, 0600); err != nil {
		t.Fatal(err)
	}
	opts.LangFonts = map[string]LangFont{"sc": {Path: body}}
	opts.SlotBind = map[string]string{"sc.regular": "700"}
	var previous, runtime []byte
	for _, compressed := range []bool{false, true} {
		opts.CompressAtlas = compressed
		ops := &variableLenderOps{fakeOps{axes: []axis{{Tag: "wght", Min: 100, Default: 100, Max: 900}}}}
		fake := &fakeAtlas{}
		drawn := map[rune][]byte{}
		render := func(ctx context.Context, sources []atlas.Source, o atlas.Options) (*atlas.Result, error) {
			for _, src := range sources {
				for _, cp := range []rune{everyday, extra} {
					if !slices.Contains(src.Charset, cp) {
						continue
					}
					data, err := os.ReadFile(src.FontPath)
					if err != nil {
						return nil, err
					}
					drawn[cp] = data
				}
			}
			return fake.generate(ctx, sources, o)
		}
		if _, err := build(t.Context(), inv, ops, opts, nil, render); err != nil {
			t.Fatal(err)
		}
		files := zipContents(t, opts.OutputZIP)
		_, data, _, _ := savedResource(t, files, "0123456789abcdef", 9)
		if !compressed {
			previous, runtime = drawn[everyday], data
			if len(previous) == 0 || drawn[extra] != nil {
				t.Fatal("unexpected everyday coverage")
			}
			continue
		}
		if !bytes.Equal(data, runtime) {
			t.Error("runtime font changed")
		}
		if !bytes.Equal(drawn[everyday], previous) {
			t.Error("BC7 replaced the everyday piece")
		}
		for _, cp := range []rune{everyday, extra} {
			face, err := inventory.InspectFace(drawn[cp])
			if err != nil {
				t.Fatal(err)
			}
			if face.Weight != 700 || face.Advances[cp] != 375 {
				t.Errorf("%U got weight %d, advance %d", cp, face.Weight, face.Advances[cp])
			}
		}
	}
}
