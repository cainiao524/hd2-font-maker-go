package pipeline

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"hd2font/native/internal/atlas"
	"hd2font/native/internal/coverage"
	"hd2font/native/internal/inventory"
)

func TestLatinDoesNotImplicitlyReplaceItsSteelworksWrapper(t *testing.T) {
	inv, o := pipelineFixture(t)
	// This verifies the wrapped font. The fixture's single-font synthetic
	// Western sheet has no multi-font atlas binding and is not under test.
	inv.Resources = slices.DeleteFunc(inv.Resources, func(r *inventory.Resource) bool {
		return r.Archive == latinArchive && (r.Kind == "font" || r.Kind == "texture")
	})
	f := faceFixture(t, "Steelworks for HELLDIVERS 2", 400, '?', 'A')
	inv.Faces[f.Digest] = f
	inv.Groups["latin"] = append(inv.Groups["latin"], f)
	inv.Groups["special"] = []*inventory.Face{f}
	inv.Resources = append(inv.Resources, resourceFixture(latinArchive, "otf", 91, wrappedFont(f), f))
	o.Languages = []string{"tc"}
	for _, on := range []bool{false, true} {
		o.ReplaceSteelworks = on
		r, err := build(context.Background(), inv, &fakeOps{}, o, nil, (&fakeAtlas{}).generate)
		if err != nil {
			t.Fatal(err)
		}
		wrote := false
		for _, res := range r.Resources {
			if res.Archive == latinArchive && res.ID == "000000000000005b" {
				wrote = true
			}
		}
		if wrote != on {
			t.Fatal("Western routing overrode faction checkbox", on, wrote)
		}
	}
}

func TestLatinDoesNotTouchRussianArchive(t *testing.T) {
	inv, options := pipelineFixture(t)
	options.Languages = []string{"latin"}
	if _, err := build(context.Background(), inv, &fakeOps{}, options, nil, (&fakeAtlas{}).generate); err != nil {
		t.Fatal(err)
	}
	files := zipContents(t, options.OutputZIP)
	if _, ok := files["Fonts/0de4b81e19a79aa8.patch_0"]; ok {
		t.Fatal("Latin replaced the Russian archive")
	}
	if _, ok := files["Fonts/41c8eff8188e4862.patch_0"]; !ok {
		t.Fatal("Latin did not replace its own archive")
	}
}

func TestRussianLeavesEnglishNimbus(t *testing.T) {
	inv, options := pipelineFixture(t)
	chars := append([]rune{'?', 'A'}, cyrillic66()...)
	raw, err := syntheticFont("Synthetic Cyrillic", 500, 1000, chars)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(options.FontPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	nimbus := inv.Groups["latin"][0]
	inv.Groups["ru"] = []*inventory.Face{nimbus}
	before := append([]byte(nil), resourceBy(inv, "41c8eff8188e4862", "ttf").Payload...)
	options.Languages = []string{"ru"}
	if _, err = build(context.Background(), inv, &fakeOps{}, options, nil, (&fakeAtlas{}).generate); err != nil {
		t.Fatal(err)
	}
	files := zipContents(t, options.OutputZIP)
	if _, ok := files["Fonts/41c8eff8188e4862.patch_0"]; ok {
		t.Fatal("Russian replaced the English Nimbus archive")
	}
	if _, ok := files["Fonts/0de4b81e19a79aa8.patch_0"]; !ok {
		t.Fatal("Russian did not replace its own archive")
	}
	if got := resourceBy(inv, "41c8eff8188e4862", "ttf").Payload; string(got) != string(before) {
		t.Fatal("English Nimbus payload changed")
	}
}

func TestRussianRefusesMissingCyrillic(t *testing.T) {
	inv, options := pipelineFixture(t)
	ru := faceFixture(t, "TT Supermolot Neue Medium", 500, '?', 'A', 0x0410)
	inv.Groups["ru"] = []*inventory.Face{ru}
	options.Languages = []string{"ru"}
	if _, err := build(context.Background(), inv, &fakeOps{}, options, nil, (&fakeAtlas{}).generate); err == nil {
		t.Fatal("accepted a Russian font without the 66 cyrillic letters")
	}
}

func TestKeptSlotKeepsItsAtlas(t *testing.T) {
	inv, options := pipelineFixture(t)
	options.Languages = []string{"sc", "latin"}
	options.SlotKeep = map[string]bool{"sc.regular": true}
	generator := &fakeAtlas{}
	report, err := build(context.Background(), inv, &fakeOps{}, options, nil, generator.generate)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range report.Atlases {
		if a.Archive == scArchive {
			t.Fatalf("kept Simplified slot was redrawn: %+v", a)
		}
	}
	if len(report.Atlases) == 0 {
		t.Fatal("the Latin sheet was not redrawn")
	}
	for _, sources := range generator.calls {
		for _, source := range sources {
			if strings.Contains(source.Name, "Ying Hei") {
				t.Fatalf("an atlas was generated for the kept Ying Hei slot: %+v", sources)
			}
		}
	}
}

func TestCJKAtlasModes(t *testing.T) {
	if len(coverage.ForLanguage("sc")) < 8000 {
		t.Fatalf("SC completion set = %d", len(coverage.ForLanguage("sc")))
	}
	// "replace" is a setting saved by test3–test6; it now builds as append.
	for _, mode := range []string{"replace", "append", "complete"} {
		t.Run(mode, func(t *testing.T) {
			inv, options := pipelineFixture(t)
			options.Languages = []string{"sc"}
			options.AtlasModes = map[string]string{"sc": mode}
			if _, err := build(context.Background(), inv, &fakeOps{}, options, nil, (&fakeAtlas{}).generate); err != nil {
				t.Fatal(err)
			}
			files := zipContents(t, options.OutputZIP)
			for _, archive := range []string{ruArchive, latinArchive} {
				if _, ok := files["Fonts/"+archive+".patch_0"]; ok {
					t.Fatalf("SC %s mode emitted %s", mode, archive)
				}
			}
			_, payload, _, _ := savedResource(t, files, scArchive, 5)
			keys, err := atlas.GlyphKeys(payload)
			if err != nil {
				t.Fatal(err)
			}
			set := map[uint32]bool{}
			for _, cp := range keys {
				set[cp] = true
			}
			if !set[0x4e2d] {
				t.Fatal("replace target U+4E2D missing")
			}
			if !set[0x4e8c] {
				t.Fatal(mode, "did not append the custom font's extra character")
			}
			if mode == "complete" && !set[0x4e09] {
				t.Fatal("complete mode missed U+4E09 from the original face")
			}
			if mode != "complete" && set[0x4e09] {
				t.Fatal("append mode pulled a character only the completion set would add")
			}
		})
	}
}

func TestEmojiToggleLeavesFactionFonts(t *testing.T) {
	inv, options := v13ScopeFixture(t)
	raw, err := syntheticFont("Synthetic Emoji", 400, 1000, []rune{'?', 'A', 0x1f601})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(options.FontPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	options.Languages = []string{"latin"}
	options.IncludeSymbols = true
	options.ReplaceEmoji = true
	if _, err = build(context.Background(), inv, &fakeOps{}, options, nil, (&fakeAtlas{}).generate); err != nil {
		t.Fatal(err)
	}
	files := zipContents(t, options.OutputZIP)
	if _, ok := files["Fonts/1111111111111111.patch_0"]; !ok {
		t.Fatal("emoji slot was not replaced")
	}
	if _, ok := files["Fonts/2222222222222222.patch_0"]; ok {
		t.Fatal("faction font was replaced by the emoji toggle")
	}
	if _, ok := files["Fonts/"+ruArchive+".patch_0"]; ok {
		t.Fatal("emoji build replaced the Russian archive")
	}
}

func resourceBy(inv *inventory.Inventory, archive, kind string) *inventory.Resource {
	for _, r := range inv.Resources {
		if r.Archive == archive && r.Kind == kind {
			return r
		}
	}
	return nil
}

func TestLatinChineseAppendsUnderTheLatinSheet(t *testing.T) {
	for _, on := range []bool{false, true} {
		inv, options := pipelineFixture(t)
		options.Languages = []string{"latin"}
		options.LatinChinese = on
		fake := &fakeAtlas{}
		inked := func(ctx context.Context, sources []atlas.Source, opts atlas.Options) (*atlas.Result, error) {
			result, err := fake.generate(ctx, sources, opts)
			if err != nil {
				return nil, err
			}
			for cp, g := range result.Glyphs {
				g.AtlasBounds = &atlas.Bounds{Right: 1, Bottom: 1}
				g.PlaneBounds = &atlas.Bounds{Right: .5, Bottom: .5}
				result.Glyphs[cp] = g
			}
			return result, nil
		}
		report, err := build(context.Background(), inv, &fakeOps{}, options, nil, inked)
		if err != nil {
			t.Fatal(err)
		}
		latin := 0
		for _, a := range report.Atlases {
			switch a.Group {
			case "ru":
				if a.AppendedChinese != 0 {
					t.Fatalf("Russian sheet got Chinese: %+v", a)
				}
			case "latin":
				latin++
				if on && a.AppendedChinese == 0 {
					t.Fatalf("Latin sheet has no appended Chinese: %+v", a)
				}
				if !on && a.AppendedChinese != 0 {
					t.Fatalf("Chinese appended with the option off: %+v", a)
				}
				if on && a.OriginalSlots == nil {
					t.Fatalf("Latin glyphs left their original slots: %+v", a)
				}
			}
		}
		if latin == 0 {
			t.Fatal("no Latin sheet was built")
		}
	}
}
