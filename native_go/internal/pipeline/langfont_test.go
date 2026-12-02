package pipeline

import (
	"context"
	"os"
	"slices"
	"testing"

	"hd2font/native/internal/atlas"
	"hd2font/native/internal/inventory"
)

func TestSlotTierDefaultsAndRebind(t *testing.T) {
	if got := DefaultSlotTier("sc.bold", 400); got != 700 {
		t.Fatalf("sc bold tier = %d", got)
	}
	if got := DefaultSlotTier("ru.medium", 700); got != 500 {
		t.Fatalf("ru medium tier = %d", got)
	}
	if got := DefaultSlotTier("latin.regular", 700); got != 400 {
		t.Fatalf("latin regular tier = %d", got)
	}
	// Ying Hei PRC W5 is 500, the row the main font already fills unchanged.
	if got := DefaultSlotTier("sc.regular", 0); got != 500 {
		t.Fatalf("sc regular tier = %d", got)
	}
	if got := DefaultSlotTier("ko.yoon", 730); got != 700 {
		t.Fatalf("korean tier follows OS/2 weight, got %d", got)
	}
	tier, face, kept := SlotChoice(nil, map[string]bool{"sc.bold": true}, "sc.bold", 700)
	if !kept || tier != 0 || face != -1 {
		t.Fatalf("saved keep-original was not honored: %d %d %v", tier, face, kept)
	}
	tier, face, kept = SlotChoice(map[string]string{"sc.regular": "700"}, nil, "sc.regular", 500)
	if kept || tier != 700 || face != -1 {
		t.Fatalf("rebind = %d face %d kept %v", tier, face, kept)
	}
	_, face, kept = SlotChoice(map[string]string{"jp.bold": "face:1"}, nil, "jp.bold", 700)
	if kept || face != 1 {
		t.Fatalf("family face = %d kept %v", face, kept)
	}
}

func TestLanguageFontIsolatesAndInherits(t *testing.T) {
	inv, options := pipelineFixture(t)
	main, err := syntheticFont("Main Latin", 500, 1000, []rune{'?', 'A', 'B'})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(options.FontPath, main, 0600); err != nil {
		t.Fatal(err)
	}
	scPath := options.FontPath + ".sc.ttf"
	scFont, err := syntheticFont("SC Only", 500, 1000, []rune{'?', 'A', 0x4e2d, 0x9f98})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(scPath, scFont, 0600); err != nil {
		t.Fatal(err)
	}
	options.Languages = []string{"sc", "latin"}
	options.LangFonts = map[string]LangFont{"sc": {Path: scPath}}
	if _, err = build(context.Background(), inv, &fakeOps{}, options, nil, (&fakeAtlas{}).generate); err != nil {
		t.Fatal(err)
	}
	files := zipContents(t, options.OutputZIP)
	_, scOut, _, _ := savedResource(t, files, "09caa46bc556e38f", 4)
	scFace, err := inventory.InspectFace(scOut[16:])
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := scFace.Chars[0x9f98]; !ok {
		t.Fatal("simplified output did not use its own font")
	}
	_, latinOut, _, _ := savedResource(t, files, "41c8eff8188e4862", 4)
	latinFace, err := inventory.InspectFace(latinOut[16:])
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := latinFace.Chars[0x9f98]; ok {
		t.Fatal("latin inherited the simplified font")
	}
	if _, ok := latinFace.Chars['A']; !ok {
		t.Fatal("latin did not inherit the main font")
	}
}

func TestLanguageFontRebindUsesTheChosenTier(t *testing.T) {
	inv, options := pipelineFixture(t)
	options.Languages = []string{"sc"}
	options.SlotBind = map[string]string{"sc.regular": "700"}
	ops := &fakeOps{}
	report, err := build(context.Background(), inv, ops, options, nil, (&fakeAtlas{}).generate)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, use := range report.SlotUses {
		if use.ID == "sc.regular" && use.Tier == 700 && use.Source == "main" && !use.Kept {
			found = true
		}
	}
	if !found {
		t.Fatalf("slot report = %+v", report.SlotUses)
	}
	saw := false
	for _, style := range ops.styles {
		if style.weight == 600 {
			saw = true
		}
	}
	if !saw {
		t.Fatalf("rebinding regular to 700 did not request bold emphasis: %+v", ops.styles)
	}
}

func TestRussianLanguageFontDoesNotChangeEnglish(t *testing.T) {
	inv, options := pipelineFixture(t)
	main, err := syntheticFont("Main Latin", 500, 1000, []rune{'?', 'A'})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(options.FontPath, main, 0600); err != nil {
		t.Fatal(err)
	}
	chars := append([]rune{'?', 'A'}, cyrillic66()...)
	ruRaw, err := syntheticFont("Russian Only", 500, 1000, chars)
	if err != nil {
		t.Fatal(err)
	}
	ruPath := options.FontPath + ".ru.ttf"
	if err = os.WriteFile(ruPath, ruRaw, 0600); err != nil {
		t.Fatal(err)
	}
	nimbus := inv.Groups["latin"][0]
	inv.Groups["ru"] = []*inventory.Face{nimbus}
	options.Languages = []string{"ru"}
	options.LangFonts = map[string]LangFont{"ru": {Path: ruPath}}
	if _, err = build(context.Background(), inv, &fakeOps{}, options, nil, (&fakeAtlas{}).generate); err != nil {
		t.Fatal(err)
	}
	files := zipContents(t, options.OutputZIP)
	if _, ok := files["Fonts/41c8eff8188e4862.patch_0"]; ok {
		t.Fatal("russian language font changed the English archive")
	}
	_, payload, _, _ := savedResource(t, files, ruArchive, 4)
	face, err := inventory.InspectFace(payload[16:])
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := face.Chars[0x0401]; !ok {
		t.Fatal("russian output missed its own cyrillic")
	}
}

func TestInheritedRussianFontIsCheckedForCyrillic(t *testing.T) {
	inv, options := pipelineFixture(t)
	ru := faceFixture(t, "TT Supermolot Neue Medium", 500, '?', 'A', 0x0410)
	inv.Groups["ru"] = []*inventory.Face{ru}
	options.Languages = []string{"ru"}
	if _, err := build(context.Background(), inv, &fakeOps{}, options, nil, (&fakeAtlas{}).generate); err == nil {
		t.Fatal("inherited main font was not checked for cyrillic")
	}
}

func TestAppendUsesTheLanguageFont(t *testing.T) {
	inv, options := pipelineFixture(t)
	main, err := syntheticFont("Main", 500, 1000, []rune{'?', 'A'})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(options.FontPath, main, 0600); err != nil {
		t.Fatal(err)
	}
	scPath := options.FontPath + ".sc.ttf"
	// U+4E8C is in the Simplified standard set; U+9F98 is not, so append
	// takes only the first.
	scFont, err := syntheticFont("SC Extra", 500, 1000, []rune{'?', 'A', 0x4e8c, 0x9f98})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(scPath, scFont, 0600); err != nil {
		t.Fatal(err)
	}
	options.Languages = []string{"sc"}
	options.LangFonts = map[string]LangFont{"sc": {Path: scPath}}
	options.AtlasModes = map[string]string{"sc": "append"}
	if _, err = build(context.Background(), inv, &fakeOps{}, options, nil, (&fakeAtlas{}).generate); err != nil {
		t.Fatal(err)
	}
	files := zipContents(t, options.OutputZIP)
	_, payload, _, _ := savedResource(t, files, scArchive, 5)
	keys, err := atlas.GlyphKeys(payload)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(keys, uint32(0x4e8c)) {
		t.Fatalf("append did not take the language font's extra character: %U", keys)
	}
	if slices.Contains(keys, uint32(0x9f98)) {
		t.Fatalf("append took U+9F98 from outside the standard set: %U", keys)
	}
}
