package mygoapp

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFillIsOneChoice(t *testing.T) {
	output := os.Getenv("HD2_MYGO_SCREENSHOTS")
	for _, locale := range Locales {
		for _, width := range []int{1140, 540} {
			a := testApp(t, nil)
			a.settings.Locale, a.localeName = locale.Code, locale.Name
			a.settings.Languages = []string{"sc", "tc", "latin"}
			tt := ui.NewTester(a.view, width, 3600)
			if err := tt.Click(a.t("adv.fill")); err != nil {
				t.Fatal(locale.Code, err)
			}
			tt.Advance(400 * time.Millisecond)
			if a.settings.Fill != FillCJK || !tt.HasText(a.t("fill.note.cjk")) {
				t.Fatalf("%s: default is %q", locale.Code, a.settings.Fill)
			}
			for _, c := range []struct{ label, fill, note string }{
				{"fill.all", FillAll, "fill.note.all"}, {"adv.off", FillNone, "fill.note.none"}, {"fill.cjk", FillCJK, "fill.note.cjk"},
			} {
				a.settings.Fill = c.fill
				tt.Frame()
				if !tt.HasText(a.t(c.note)) || !tt.HasText(a.t(c.label)) {
					t.Errorf("%s %d: %s is not shown", locale.Code, width, c.label)
				}
			}
			if err := tt.Click(a.t("fill.all")); err != nil {
				t.Fatal(locale.Code, err)
			}
			if a.settings.Fill != FillAll {
				t.Errorf("%s: a click on all languages gave %q", locale.Code, a.settings.Fill)
			}
			if r, ok := tt.Find(a.t("fill.all")); !ok || r.X < 0 || r.X+r.W > float32(width)+1 {
				t.Errorf("%s %d: %+v is clipped", locale.Code, width, r)
			}
			if output != "" {
				savePNG(t, filepath.Join(output, "fill-"+fmtName(locale.Code, width)), tt.Image())
			}
		}
	}
}
