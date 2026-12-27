package mygoapp

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// batchFonts imports one single-face file per entry, in order.
func batchFonts(t *testing.T, languages []string, faces ...FontFace) *application {
	t.Helper()
	b := batchBackend()
	a := testApp(t, b)
	a.settings.Locale, a.localeName = "zh-TW", "繁體中文"
	a.settings.Languages = languages
	var paths []string
	for _, face := range faces {
		path := face.Name + ".ttf"
		face.Style.Family, face.Style.Width = face.Name, 5
		b.infos[path] = FontInfo{Path: path, Faces: []FontFace{face}}
		paths = append(paths, path)
	}
	a.inspectFonts(paths)
	awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
	return a
}

func madeFor(name, lang string, weight int, covers ...string) FontFace {
	return FontFace{Name: name, MadeFor: lang, Covers: covers, Style: FaceStyle{Weight: weight}}
}

func TestBatchImportGivesEachLanguageItsFonts(t *testing.T) {
	a := batchFonts(t, slices.Clone(gameLanguages),
		madeFor("Hans", "sc", 400, "sc", "tc", "jp", "ru", "latin"), madeFor("Hans Bold", "sc", 700, "sc", "tc", "jp", "ru", "latin"),
		madeFor("Hant", "tc", 400, "tc", "latin"), madeFor("Hant Bold", "tc", 700, "tc", "latin"),
		madeFor("Jpan", "jp", 400, "jp", "latin"), madeFor("Kore", "ko", 400, "ko", "latin"), madeFor("Western", "latin", 500, "ru", "latin"))
	check := func(lang, body, title string, adapted bool) {
		t.Helper()
		r := a.groupRows(lang)
		if r[400].face.Path != body+".ttf" || r[500].face.Path != body+".ttf" || r[700].face.Path != title+".ttf" || r[700].adapted == "synthetic_emphasis" != adapted {
			t.Errorf("%s: %+v", lang, r)
		}
	}
	check("sc", "Hans", "Hans Bold", false)
	check("tc", "Hant", "Hant Bold", false)
	check("jp", "Jpan", "Jpan", true) // no bold file, so the title is thickened
	check("ko", "Kore", "Kore", true)
	check("ru", "Western", "Western", true)
	check("latin", "Western", "Western", true)
	if len(a.settings.LangFonts) != 0 {
		t.Error("recognized fonts were stored as the user's picks")
	}
	sent := a.buildLangFonts()
	if len(sent) != len(gameLanguages) || sent["tc"].Path != "Hant.ttf" || len(sent["tc"].Family) != 1 || sent["tc"].Family[0].Path != "Hant Bold.ttf" {
		t.Errorf("the build gets %+v", sent)
	}

	tt := ui.NewTester(func(c *ui.Context) { a.groupEditor(c) }, 515, 900)
	choose := func(label, value string) { clickEditor(t, tt, label); clickEditor(t, tt, value) }
	if !tt.HasText("人工加粗") {
		t.Errorf("table: %v", tt.Texts())
	}
	// One cell changes and returns without touching the others.
	choose("日語 · 標題（700）", "Hant Bold")
	check("jp", "Jpan", "Hant Bold", false)
	check("tc", "Hant", "Hant Bold", false)
	choose("日語 · 標題（700）", "Jpan · 自動")
	check("jp", "Jpan", "Jpan", true)
	if len(a.settings.LangFonts) != 0 {
		t.Error("a cell set back to automatic is still stored")
	}
	// A choice for all languages goes before the recognized ones, but not
	// before one made for a single language.
	choose("韓語 · 標題（700）", "Hans Bold")
	choose("全部語言 · 標題（700）", "Hant Bold")
	check("sc", "Hans", "Hant Bold", false)
	check("jp", "Jpan", "Hant Bold", false)
	check("ko", "Kore", "Hans Bold", false)
	a.removeFontFile("Hant.ttf")
	awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
	if r := a.groupRows("tc"); r[500].face.Path != "Hant Bold.ttf" {
		t.Errorf("after removing its body font tc has %+v", r)
	}
}

func TestGeneralFontsKeepTheBodyAndTitleOrder(t *testing.T) {
	all := []string{"sc", "tc", "jp", "ko", "ru", "latin"}
	for _, second := range []string{"", "sc"} {
		a := batchFonts(t, []string{"sc", "tc"}, madeFor("Body", "", 500, all...), madeFor("Title", second, 500, all...))
		for _, lang := range []string{"sc", "tc"} {
			if r := a.groupRows(lang); r[500].face.Path != "Body.ttf" || r[700].face.Path != "Title.ttf" {
				t.Errorf("%q, %s: %+v", second, lang, r)
			}
		}
	}
	// Two languages' fonts are not a body and a title.
	a := batchFonts(t, []string{"sc", "tc"}, madeFor("Hans", "sc", 400, "sc", "tc"), madeFor("Hant", "tc", 400, "tc"))
	if sc, tc := a.groupRows("sc"), a.groupRows("tc"); sc[700].face.Path != "Hans.ttf" || tc[500].face.Path != "Hant.ttf" {
		t.Errorf("sc %+v, tc %+v", sc, tc)
	}
	// One font for everything leaves nothing to sort.
	if a = batchFonts(t, []string{"tc"}, madeFor("Only", "sc", 500, all...)); a.langPath("tc") != "" {
		t.Error("a lone font became a language's own")
	}
}

func TestFontTableScreens(t *testing.T) {
	output := os.Getenv("HD2_MYGO_SCREENSHOTS")
	for _, locale := range Locales {
		for _, width := range []int{1140, 540} {
			a := batchFonts(t, slices.Clone(gameLanguages), madeFor("Noto Sans SC", "sc", 400, "sc", "tc", "latin"), madeFor("Noto Sans SC Bold", "sc", 700, "sc", "tc", "latin"),
				madeFor("Noto Sans TC", "tc", 400, "tc", "latin"), madeFor("Noto Sans TC Bold", "tc", 700, "tc", "latin"), madeFor("Noto Sans JP", "jp", 400, "jp", "latin"), madeFor("Noto Sans KR", "ko", 400, "ko", "latin"))
			a.settings.Locale, a.localeName = locale.Code, locale.Name
			tt := ui.NewTester(a.view, width, 2400)
			tt.Advance(200 * time.Millisecond)
			for _, lang := range append([]string{""}, gameLanguages...) {
				for _, title := range []string{"group.body", "group.title"} {
					label := a.scopeName(lang) + " · " + a.t(title)
					if r, ok := tt.Find(label); !ok || r.W < 60 || r.X < 0 || r.X+r.W > float32(width)+1 {
						t.Errorf("%s %d: %s at %+v", locale.Code, width, label, r)
					}
				}
			}
			if output != "" {
				savePNG(t, filepath.Join(output, "table-"+fmtName(locale.Code, width)), tt.Image())
			}
		}
	}
}

func TestVariableFontIsNotNamedAfterItsFirstWeight(t *testing.T) {
	face := FontFace{Name: "Sans Thin", Style: FaceStyle{Family: "Sans", Subfamily: "Thin", Weight: 100}}
	if got := candidate("a.ttf", face).Name; got != "Sans Thin" {
		t.Errorf("static face = %q", got)
	}
	face.Axes = []AxisInfo{{Tag: "wght", Min: 100, Default: 100, Max: 900}}
	if got := candidate("a.ttf", face).Name; got != "Sans" {
		t.Errorf("variable face = %q", got)
	}
}
