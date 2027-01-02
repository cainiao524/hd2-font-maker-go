package pipeline

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"hd2font/native/internal/archiveio"
	"hd2font/native/internal/atlas"
	"hd2font/native/internal/fontcore"
	"hd2font/native/internal/inventory"
	"hd2font/native/internal/sfntio"
)

// Opt-in native integration uses authored synthetic outlines only. It is kept
// separate from the parent's full saved-inventory performance benchmark.
func TestIndependentTitleSourceChangesOnlyTitleInk(t *testing.T) {
	if os.Getenv("HD2_NATIVE_PIPELINE_TEST") != "1" {
		t.Skip("native font and atlas tools required")
	}
	inv, opts := pipelineFixture(t)
	// Both Simplified sheets share an archive. Use their actual binding IDs
	// with small authored fixtures so an archive-wide override cannot pass.
	chars := []rune("?ABCDEFGH中三")
	keys := make([]uint32, len(chars))
	for i, cp := range chars {
		keys[i] = uint32(cp)
	}
	inv.Resources = nil
	inv.Groups["sc"] = nil
	const bodyTexture, titleTexture = 0xf14daed0a7d38271, 0x1a87fa21dafbd90e
	for _, slot := range []struct {
		name                 string
		weight               int
		font, table, texture uint64
	}{
		{"M Ying Hei PRC W5", 500, 4, 0xfbb35bee675f2295, bodyTexture},
		{"M XiangHe Hei SC Pro Bold", 700, 7, 0xe01b1c60bb279a7c, titleTexture},
	} {
		face := faceFixture(t, slot.name, slot.weight, chars...)
		inv.Faces[face.Digest] = face
		inv.Groups["sc"] = append(inv.Groups["sc"], face)
		texture := resourceFixture(scArchive, "texture", slot.texture, textureFixture())
		texture.Entry.GPUSize, texture.MissingParts = 20, []string{"gpu"}
		inv.Resources = append(inv.Resources, resourceFixture(scArchive, "ttf", slot.font, wrappedFont(face), face), resourceFixture(scArchive, "font", slot.table, bakedFixture(keys)), texture)
	}
	widenTextures(inv, 256)
	bin, err := filepath.Abs(filepath.Join("..", "..", "bin"))
	if err != nil {
		t.Fatal(err)
	}
	opts.BinDir, opts.AtlasExecutable = bin, filepath.Join(bin, "../../vendor/msdf-atlas-gen/msdf-atlas-gen.exe")
	opts.Languages = []string{"sc"}
	opts.AssignedSources = true
	opts.WeightFaces = map[int]int{400: 0, 500: 0, 700: 1}
	opts.SlotBind = map[string]string{}
	opts.Workers = 1
	for i, name := range []string{"Body Medium", "Display Medium"} {
		raw, err := syntheticFont(name, 500, 1024, chars)
		if err != nil {
			t.Fatal(err)
		}
		path := opts.FontPath
		if i == 1 {
			path = filepath.Join(t.TempDir(), "display.ttf")
			opts.Family = []FontFace{{Path: path}}
			face, err := sfntio.Parse(raw, 0)
			if err != nil {
				t.Fatal(err)
			}
			count := int(binary.BigEndian.Uint16(face.Tables["hhea"][34:]))
			for i := 0; i < count; i++ {
				binary.BigEndian.PutUint16(face.Tables["hmtx"][i*4:], 768)
			}
			binary.BigEndian.PutUint16(face.Tables["hhea"][10:], 768)
			raw, err = face.Bytes()
			if err != nil {
				t.Fatal(err)
			}
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	processor, err := fontcore.NewProcessor(bin, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer processor.Close()
	type result struct{ body, bodyPixels, title, titlePixels []byte }
	generate := func(rawTitle, match bool) result {
		t.Helper()
		opts.MatchWeights, opts.RawWeights = match, map[int]bool{700: rawTitle}
		report, err := Build(context.Background(), inv, processor, opts, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !report.OfflineReadbackVerified {
			t.Fatal("package verification failed")
		}
		expectedTitle, expectedAdvance := "Display Medium", 0.75
		if opts.SlotBind["sc.bold"] == "500" {
			expectedTitle, expectedAdvance = "Body Medium", 0.5
		}
		seen := map[string]bool{}
		for _, use := range report.SlotUses {
			seen[use.ID] = true
			adapt := !rawTitle
			if _, raw, direct := SlotFontBinding(opts.SlotBind["sc.bold"]); direct {
				adapt = !raw
			}
			if use.ID == "sc.bold" && (use.FontName != expectedTitle || (use.Method == "family_synthetic_emphasis") != (match && adapt && expectedTitle == "Display Medium")) {
				t.Fatalf("title slot resolved incorrectly: %+v", use)
			}
			if use.ID == "sc.regular" && (use.FontName != "Body Medium" || use.Method != "family_face") {
				t.Fatalf("body slot resolved incorrectly: %+v", use)
			}
		}
		if !seen["sc.bold"] || !seen["sc.regular"] {
			t.Fatal("missing Simplified slot report")
		}
		files := zipContents(t, opts.OutputZIP)
		_, body, _, _ := savedResource(t, files, scArchive, 4)
		_, title, _, _ := savedResource(t, files, scArchive, 7)
		_, _, _, bodyPixels := savedResource(t, files, scArchive, bodyTexture)
		_, _, _, titlePixels := savedResource(t, files, scArchive, titleTexture)
		face, err := inventory.InspectFace(title[16:])
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(float64(face.Advances['A'])/float64(face.UPM)-expectedAdvance) > 0.002 {
			t.Fatal("title resource used the wrong font's drawing metrics")
		}
		return result{body, bodyPixels, title, titlePixels}
	}
	adapted, raw := generate(false, true), generate(true, true)
	if len(raw.titlePixels) == 0 || len(raw.bodyPixels) == 0 {
		t.Fatal("missing atlas pixels")
	}
	if !bytes.Equal(raw.body, adapted.body) || !bytes.Equal(raw.bodyPixels, adapted.bodyPixels) {
		t.Fatal("changing title adaptation altered body output")
	}
	if bytes.Equal(raw.title, adapted.title) || bytes.Equal(raw.titlePixels, adapted.titlePixels) {
		t.Fatalf("automatic title adaptation: identical runtime=%v, identical atlas=%v", bytes.Equal(raw.title, adapted.title), bytes.Equal(raw.titlePixels, adapted.titlePixels))
	}
	opts.SlotBind["sc.bold"] = "700"
	explicit := generate(false, true)
	if !bytes.Equal(adapted.title, explicit.title) || !bytes.Equal(adapted.titlePixels, explicit.titlePixels) {
		t.Fatal("explicit 700 differs from inherited 700")
	}
	off := generate(false, false)
	if !bytes.Equal(raw.title, off.title) || !bytes.Equal(raw.titlePixels, off.titlePixels) {
		t.Fatal("turning off adaptation lost the assigned title source")
	}
	opts.SlotBind["sc.bold"] = "500"
	rebound := generate(false, true)
	if !bytes.Equal(adapted.body, rebound.body) || !bytes.Equal(adapted.bodyPixels, rebound.bodyPixels) || !bytes.Equal(rebound.titlePixels, rebound.bodyPixels) {
		t.Fatal("rebind failed to use the body row only for the title")
	}
	// Force all global rows onto body. Both the runtime and GPU textures must
	// still match the independent title, including when its own mode conflicts.
	opts.WeightFaces[700] = 0
	for _, tc := range []struct {
		binding          string
		globalRaw, match bool
		want             result
	}{{"adapt:1", true, true, adapted}, {"raw:1", false, true, raw}, {"adapt:1", false, false, raw}} {
		opts.SlotBind["sc.bold"] = tc.binding
		got := generate(tc.globalRaw, tc.match)
		if !bytes.Equal(got.body, tc.want.body) || !bytes.Equal(got.bodyPixels, tc.want.bodyPixels) || !bytes.Equal(got.title, tc.want.title) || !bytes.Equal(got.titlePixels, tc.want.titlePixels) {
			t.Fatalf("direct %s (match=%v): runtime or atlas did not follow the assigned face/mode", tc.binding, tc.match)
		}
	}
	// A language group containing the same body/title pair overrides the global
	// title; a keep or direct binding still wins exactly once within that group.
	opts.SlotBind = map[string]string{}
	opts.LangFonts = map[string]LangFont{"sc": {Path: opts.FontPath, Family: opts.Family, WeightFaces: map[int]int{400: 0, 500: 0, 700: 1}}}
	group := generate(false, true)
	if !bytes.Equal(group.body, adapted.body) || !bytes.Equal(group.bodyPixels, adapted.bodyPixels) || !bytes.Equal(group.title, adapted.title) || !bytes.Equal(group.titlePixels, adapted.titlePixels) {
		t.Fatal("language pair differs from reference body/title resource bytes")
	}
	opts.SlotBind["sc.bold"] = "keep"
	report, err := Build(context.Background(), inv, processor, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Atlases) != 1 || report.Atlases[0].Archive != scArchive {
		t.Fatal("keeping the title should build exactly one Simplified sheet")
	}
	files := zipContents(t, opts.OutputZIP)
	main := files["Fonts/"+scArchive+".patch_0"]
	reader, err := archiveio.NewReader(bytes.NewReader(main), uint64(len(main)))
	if err != nil {
		t.Fatal(err)
	}
	index, err := archiveio.ReadIndex(reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range index.Entries {
		if entry.NameID == 7 || entry.NameID == titleTexture || entry.NameID == 0xe01b1c60bb279a7c {
			t.Fatal("keep-original title was written to the output")
		}
	}
	_, _, _, keptBody := savedResource(t, files, scArchive, bodyTexture)
	if !bytes.Equal(keptBody, adapted.bodyPixels) {
		t.Fatal("keeping the title changed the body atlas")
	}
	// Build two independently assigned languages together. JP swaps the two
	// designs. Extract each runtime font, not merely the names in the report.
	const jpArchive = "f7b9c03fff72ffd3"
	const jpBodyTexture, jpTitleTexture = 0x9c753f055238d29a, 0x5e4f7e7101016c99
	for _, slot := range []struct {
		name               string
		w                  int
		id, baked, texture uint64
	}{{"MOT-Kakumin Pro R", 400, 12, 0xd5a757787d7dcb0f, jpBodyTexture}, {"MOT-Folk Pro B", 700, 13, 0xb18e66ab16af6cd4, jpTitleTexture}} {
		f := faceFixture(t, slot.name, slot.w, chars...)
		inv.Faces[f.Digest] = f
		inv.Groups["jp"] = append(inv.Groups["jp"], f)
		tex := resourceFixture(jpArchive, "texture", slot.texture, textureFixture())
		tex.Entry.GPUSize, tex.MissingParts = 20, []string{"gpu"}
		inv.Resources = append(inv.Resources, resourceFixture(jpArchive, "ttf", slot.id, wrappedFont(f), f), resourceFixture(jpArchive, "font", slot.baked, bakedFixture(keys)), tex)
	}
	widenTextures(inv, 256)
	opts.Languages = []string{"sc", "jp"}
	delete(opts.SlotBind, "sc.bold")
	opts.LangFonts["jp"] = LangFont{Path: opts.Family[0].Path, Family: []FontFace{{Path: opts.FontPath}}, WeightFaces: map[int]int{400: 0, 500: 0, 700: 1}, RawWeights: map[int]bool{400: true, 700: true}}
	for _, jpRaw := range []bool{true, false} {
		jp := opts.LangFonts["jp"]
		jp.RawWeights[700] = jpRaw
		r, err := Build(context.Background(), inv, processor, opts, nil)
		if err != nil || !r.OfflineReadbackVerified {
			t.Fatal("two-group ZIP readback", err)
		}
		z := zipContents(t, opts.OutputZIP)
		for _, resource := range []struct {
			archive string
			id      uint64
			advance float64
		}{{scArchive, 4, .5}, {scArchive, 7, .75}, {jpArchive, 12, .75}, {jpArchive, 13, .5}} {
			_, data, _, _ := savedResource(t, z, resource.archive, resource.id)
			f, e := inventory.InspectFace(data[16:])
			if e != nil || math.Abs(float64(f.Advances['A'])/float64(f.UPM)-resource.advance) > .002 {
				t.Fatalf("runtime face crossed groups: %s/%d", resource.archive, resource.id)
			}
		}
		_, _, _, scB := savedResource(t, z, scArchive, bodyTexture)
		_, _, _, scT := savedResource(t, z, scArchive, titleTexture)
		_, _, _, jpB := savedResource(t, z, jpArchive, jpBodyTexture)
		_, _, _, jpT := savedResource(t, z, jpArchive, jpTitleTexture)
		if !bytes.Equal(scB, adapted.bodyPixels) || !bytes.Equal(scT, adapted.titlePixels) || !bytes.Equal(jpB, raw.titlePixels) {
			t.Fatal("changing JP altered SC or lost JP body identity")
		}
		if bytes.Equal(jpT, raw.bodyPixels) != jpRaw {
			t.Fatal("JP title texture did not follow its own drawing mode")
		}
	}
}

func TestNativeSyntheticBuild(t *testing.T) {
	if os.Getenv("HD2_NATIVE_PIPELINE_TEST") != "1" {
		t.Skip("set HD2_NATIVE_PIPELINE_TEST=1 after native processor validation")
	}
	bin, err := filepath.Abs(filepath.Join("..", "..", "bin"))
	if err != nil {
		t.Fatal(err)
	}
	for _, outlines := range []bool{false, true} {
		name := "original-outlines"
		if outlines {
			name = "processed-outlines"
		}
		t.Run(name, func(t *testing.T) {
			inv, options := pipelineFixture(t)
			widenTextures(inv, 256)
			options.Languages = []string{"sc", "latin"}
			options.BinDir = bin
			options.ProcessOutlines = outlines
			options.AtlasExecutable = filepath.Join(bin, "..", "..", "vendor", "msdf-atlas-gen", "msdf-atlas-gen.exe")
			processor, err := fontcore.NewProcessor(bin, 2)
			if err != nil {
				t.Fatal(err)
			}
			defer processor.Close()
			report, err := Build(context.Background(), inv, processor, options, func(message string) { t.Log(message) })
			if err != nil {
				t.Fatal(err)
			}
			if !report.FullReplacement || !report.OfflineReadbackVerified || len(report.Atlases) != 2 || report.ZIPSHA256 == "" {
				t.Fatal("native build report is incomplete")
			}
		})
	}
}

func TestNativeBC7Build(t *testing.T) {
	if os.Getenv("HD2_NATIVE_PIPELINE_TEST") != "1" {
		t.Skip("native font and atlas tools required")
	}
	inv, opts := pipelineFixture(t)
	widenTextures(inv, 256)
	bin, err := filepath.Abs("../../bin")
	if err != nil {
		t.Fatal(err)
	}
	opts.BinDir = bin
	opts.AtlasExecutable = filepath.Join(opts.BinDir, "../../vendor/msdf-atlas-gen/msdf-atlas-gen.exe")
	opts.CompressAtlas = true
	processor, err := fontcore.NewProcessor(opts.BinDir, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer processor.Close()
	report, err := Build(t.Context(), inv, processor, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !report.OfflineReadbackVerified || len(report.Atlases) != 1 || report.Atlases[0].Format != "bc7" {
		t.Fatal("missing verified BC7 atlas")
	}
	files := zipContents(t, opts.OutputZIP)
	_, table, _, _ := savedResource(t, files, scArchive, 5)
	_, header, stream, gpu := savedResource(t, files, scArchive, 6)
	keys, err := atlas.GlyphKeys(table)
	if err != nil || !slices.Contains(keys, 0x1f600) {
		t.Fatalf("missing supplementary character: %U, %v", keys, err)
	}
	w, h := report.Atlases[0].Width, report.Atlases[0].Height
	if w != 256 || h%64 != 0 || len(stream) != 0 || binary.LittleEndian.Uint32(header[320:]) != 98 || len(gpu) < w*h {
		t.Fatalf("invalid BC7 texture: %dx%d, %d GPU bytes", w, h, len(gpu))
	}
}

func TestNativeFamilyAtlasUsesSiblingGlyphs(t *testing.T) {
	if os.Getenv("HD2_NATIVE_PIPELINE_TEST") != "1" {
		t.Skip("set HD2_NATIVE_PIPELINE_TEST=1 for native family atlas integration")
	}
	bin, err := filepath.Abs(filepath.Join("..", "..", "bin"))
	if err != nil {
		t.Fatal(err)
	}
	for _, outlines := range []bool{false, true} {
		t.Run(fmt.Sprintf("outlines=%v", outlines), func(t *testing.T) {
			inv, _ := pipelineFixture(t)
			widenTextures(inv, 256)
			opts := familyFixture(t)
			// Only the Bold sibling draws U+570B. Its authored advance (0.75 em)
			// differs from the original game's 0.5 em, so source errors are visible.
			raw, err := os.ReadFile(opts.Family[0].Path)
			if err != nil {
				t.Fatal(err)
			}
			f, err := sfntio.Parse(raw, 0)
			if err != nil {
				t.Fatal(err)
			}
			upm := binary.BigEndian.Uint16(f.Tables["head"][18:])
			count := binary.BigEndian.Uint16(f.Tables["hhea"][34:])
			for i := 0; i < int(count); i++ {
				binary.BigEndian.PutUint16(f.Tables["hmtx"][4*i:], upm*3/4)
			}
			binary.BigEndian.PutUint16(f.Tables["hhea"][10:], upm*3/4)
			raw, err = f.Bytes()
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(opts.Family[0].Path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			opts.BinDir, opts.ProcessOutlines = bin, outlines
			opts.AtlasExecutable = filepath.Join(bin, "../../vendor/msdf-atlas-gen/msdf-atlas-gen.exe")
			processor, err := fontcore.NewProcessor(bin, 2)
			if err != nil {
				t.Fatal(err)
			}
			defer processor.Close()
			familySheets := 0
			generate := func(ctx context.Context, sources []atlas.Source, options atlas.Options) (*atlas.Result, error) {
				for _, source := range sources {
					if slices.Contains(source.Charset, rune(0x570b)) && !source.Custom {
						return nil, fmt.Errorf("family U+570B was classified as an original-font fallback: %+v", source)
					}
				}
				result, err := atlas.Generate(ctx, sources, options)
				if err != nil {
					return nil, err
				}
				// Only the Traditional sheet bakes U+570B; no union copies it elsewhere.
				if !slices.Contains(options.Keys, rune(0x570b)) {
					return result, nil
				}
				familySheets++
				glyph, ok := result.Glyphs[0x570b]
				if !ok || math.Abs(glyph.Advance-0.75) > 1e-6 {
					return nil, fmt.Errorf("U+570B used game fallback instead of family Bold: advance=%g sources=%+v", glyph.Advance, result.Report.Sources)
				}
				return result, nil
			}
			report, err := build(context.Background(), inv, &nativeOps{Processor: processor}, opts, nil, generate)
			if err != nil {
				t.Fatal(err)
			}
			if familySheets == 0 {
				t.Fatal("no atlas baked U+570B from the family Bold")
			}
			if !report.OfflineReadbackVerified || len(report.Atlases) != 3 {
				t.Fatalf("family output did not verify the Latin and Chinese atlases: verified=%v atlases=%d", report.OfflineReadbackVerified, len(report.Atlases))
			}
			files := zipContents(t, opts.OutputZIP)
			for _, archive := range []string{"09caa46bc556e38f", "c0b7644cc5c4aaa8"} {
				_, payload, _, _ := savedResource(t, files, archive, 4)
				face, err := inventory.InspectFace(payload[16:])
				if err != nil {
					t.Fatal(err)
				}
				if got := float64(face.Advances[0x570b]) / float64(face.UPM); math.Abs(got-0.75) > 1e-6 {
					t.Fatalf("runtime font %s disagrees with atlas family glyph: %g", archive, got)
				}
			}
		})
	}
}

func TestNativeFamilyBuild(t *testing.T) {
	if os.Getenv("HD2_NATIVE_PIPELINE_TEST") != "1" {
		t.Skip("set HD2_NATIVE_PIPELINE_TEST=1 for native family integration")
	}
	bin, err := filepath.Abs(filepath.Join("..", "..", "bin"))
	if err != nil {
		t.Fatal(err)
	}
	for _, outlines := range []bool{false, true} {
		name := "original-outlines"
		if outlines {
			name = "processed-outlines"
		}
		t.Run(name, func(t *testing.T) {
			inv, _ := pipelineFixture(t)
			widenTextures(inv, 256)
			opts := familyFixture(t)
			opts.BinDir, opts.ProcessOutlines = bin, outlines
			opts.AtlasExecutable = filepath.Join(bin, "../../vendor/msdf-atlas-gen/msdf-atlas-gen.exe")
			processor, err := fontcore.NewProcessor(bin, 2)
			if err != nil {
				t.Fatal(err)
			}
			defer processor.Close()
			report, err := Build(context.Background(), inv, processor, opts, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(report.FamilyFaces) != 2 || !report.FullReplacement || !report.OfflineReadbackVerified {
				t.Fatal("family output did not pass native verification")
			}
			methods, names := map[int]string{}, map[int]string{}
			for _, style := range report.StyleAdaptation {
				methods[style.TargetWeight], names[style.TargetWeight] = style.Method, style.SourceName
			}
			if methods[700] != "family_face" || names[700] != "Synthetic Pixel Bold" {
				t.Fatal("native Bold was not used", methods, names)
			}
			if methods[400] != "family_face" || names[400] != "Synthetic Pixel" || methods[500] != "family_synthetic_emphasis" {
				t.Fatal("Regular and Medium sources are incorrect", methods, names)
			}
			foundTC := false
			for _, coverage := range report.Coverage {
				if coverage.Group == "tc" {
					foundTC = true
					if coverage.CustomCharacters != 3 {
						t.Fatalf("the Bold sibling's character coverage was lost: %+v", coverage)
					}
				}
			}
			if !foundTC {
				t.Fatal("missing traditional Chinese coverage report")
			}
		})
	}
}
