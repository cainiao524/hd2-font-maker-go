package mygoapp

import (
	"bytes"
	"encoding/json"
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
			if a.settings.CompressAtlas || !tt.HasText(a.t("bc7.title")) || !tt.HasText(a.t("bc7.note.off")) {
				t.Fatalf("%s: expected BC7 off by default", locale.Code)
			}
			if err := tt.Click(a.t("adv.on")); err != nil {
				t.Fatal(locale.Code, err)
			}
			tt.Frame()
			if !a.settings.CompressAtlas || !tt.HasText(a.t("bc7.note.on")) || a.settings.Fill != FillCJK {
				t.Fatalf("%s: BC7 toggle changed the fill choice or did not turn on", locale.Code)
			}
			// Both rows have an Off button. Use the compression row's height.
			off, _ := tt.Find(a.t("adv.off"))
			on, _ := tt.Find(a.t("adv.on"))
			tt.ClickAt(off.X+off.W/2, on.Y+on.H/2)
			tt.Frame()
			if a.settings.CompressAtlas || !tt.HasText(a.t("bc7.note.off")) || a.settings.Fill != FillCJK {
				t.Fatalf("%s: BC7 did not turn off independently", locale.Code)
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

func TestCompressAtlasSettings(t *testing.T) {
	s := DefaultSettings()
	raw, err := json.Marshal(s)
	if err != nil || bytes.Contains(raw, []byte("compress_atlas")) {
		t.Fatalf("default settings include compression: %s, %v", raw, err)
	}
	s.CompressAtlas = true
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(path)
	if err != nil || !bytes.Contains(raw, []byte(`"compress_atlas": true`)) {
		t.Fatalf("missing compression setting: %s, %v", raw, err)
	}
	got, err := LoadSettings(path)
	if err != nil || !got.BuildRequest.CompressAtlas {
		t.Fatalf("lost BC7 setting: %v", err)
	}
}
