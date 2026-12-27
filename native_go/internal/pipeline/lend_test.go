package pipeline

import (
	"context"
	"os"
	"slices"
	"testing"

	"hd2font/native/internal/inventory"
)

// A language with its own font borrows everyday characters from the other
// imported fonts, but not rare ones, and does without them in the runtime font
// when that would hold too many glyphs.
func TestImportedFontsLendEachOtherCharacters(t *testing.T) {
	const everyday, rare, own = '弹', '龥', '彈'
	for _, c := range []struct {
		name   string
		limit  int
		borrow bool
	}{{"room", 0, true}, {"full", 40, false}} {
		inv, options := pipelineFixture(t)
		write := func(path, name string, chars ...rune) {
			filler := []rune("?AB")
			for i := range rune(30) {
				filler = append(filler, 'a'+i%26)
			}
			slices.Sort(filler)
			data, err := syntheticFont(name, 500, 1000, append(slices.Compact(filler), chars...))
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		simplified := options.FontPath + ".sc.ttf"
		write(options.FontPath, "Traditional", own)
		write(simplified, "Simplified", everyday, rare, 0x4E01, 0x4E02, 0x4E03, 0x4E07, 0x4E08, 0x4E09, 0x4E0A, 0x4E0B, 0x4E0C, 0x4E0D)
		options.Languages = []string{"tc"}
		options.Family = []FontFace{{Path: simplified}}
		options.AssignedSources = true
		options.LangFonts = map[string]LangFont{"tc": {Path: options.FontPath}}
		drawn := &fakeAtlas{}
		if _, err := build(context.Background(), inv, &fakeOps{limit: c.limit}, options, nil, drawn.generate); err != nil {
			t.Fatal(c.name, err)
		}
		sheet := slices.ContainsFunc(drawn.keys, func(keys []rune) bool {
			return slices.Contains(keys, own) && slices.Contains(keys, everyday)
		})
		if !sheet {
			t.Errorf("%s: the sheet lacks the borrowed character", c.name)
		}
		if slices.ContainsFunc(drawn.keys, func(keys []rune) bool { return slices.Contains(keys, rare) }) {
			t.Errorf("%s: a rare character was borrowed", c.name)
		}
		_, out, _, _ := savedResource(t, zipContents(t, options.OutputZIP), "c0b7644cc5c4aaa8", 4)
		face, err := inventory.InspectFace(out[16:])
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := face.Chars[everyday]; ok != c.borrow {
			t.Errorf("%s: runtime font has the borrowed character: %v", c.name, ok)
		}
		if _, ok := face.Chars[own]; !ok {
			t.Errorf("%s: the language's own character is gone", c.name)
		}
		if _, ok := face.Chars[rare]; ok {
			t.Errorf("%s: runtime font has the rare character", c.name)
		}
	}
}
