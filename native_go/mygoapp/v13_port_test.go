package mygoapp

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestV13PortSurface(t *testing.T) {
	if Version != "2.2.8-preview.5" {
		t.Fatalf("version = %q", Version)
	}
	if !slices.Equal(gameLanguages, []string{"sc", "tc", "latin", "ru", "jp", "ko"}) {
		t.Fatalf("game font groups = %v", gameLanguages)
	}
	if len(Locales) != 14 || len(catalogs) != 14 {
		t.Fatalf("interface locales: list=%d catalogs=%d", len(Locales), len(catalogs))
	}
	for _, locale := range Locales {
		messages := catalogs[locale.Code]
		if messages["scope.selected"] == "" {
			t.Errorf("%s lacks the selected-group count", locale.Code)
		}
		if messages["weight.synthetic_thin"] == "" {
			t.Errorf("%s lacks synthetic thinning", locale.Code)
		}
		if _, old := messages["scope.supplemental"]; old {
			t.Errorf("%s retains the superseded supplemental-scope explanation", locale.Code)
		}
	}

	a := readyApp(t, &recordingBackend{requests: make(chan BuildRequest, 1)})
	tt := ui.NewTester(a.view, 1140, 2200)
	if err := tt.Click(a.t("preset.none")); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(a.t("group.latin")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.settings.Languages, []string{"latin"}) {
		t.Fatalf("Latin preset selected %v", a.settings.Languages)
	}
	reveal(t, tt, a.t("adv.emoji"))
	if err := tt.Click(a.t("adv.emoji")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	reveal(t, tt, a.t("symbols.toggle"))
	if err := tt.Click(a.t("symbols.toggle")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.settings.Languages, []string{"latin"}) || !a.settings.IncludeSymbols {
		t.Fatalf("symbol option changed game groups: %v, symbols=%v", a.settings.Languages, a.settings.IncludeSymbols)
	}
	if !tt.HasText(a.t("scope.selected", "count", "1", "total", "6")) {
		t.Fatal("selected-group count does not match active export groups")
	}
}
