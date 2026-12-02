package mygoapp

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAdvancedPanelsCollapsedAndOpen(t *testing.T) {
	a := readyApp(t, &recordingBackend{requests: make(chan BuildRequest, 1)})
	a.settings.Locale = "zh-CN"
	for _, locale := range Locales {
		if locale.Code == "zh-CN" {
			a.localeName = locale.Name
		}
	}
	a.settings.Languages = []string{"sc", "latin"}
	tt := ui.NewTester(a.view, 1200, 3200)
	if !tt.HasText(a.t("adv.summary.original")) && !tt.HasText("全部保持原版") {
		// The selected languages customize their slots, so the summary is the custom count.
	}
	if !tt.HasText("字重槽位") || !tt.HasText("补字模式") || !tt.HasText("表情字体") {
		t.Fatalf("collapsed panels missing: %v", tt.Texts())
	}
	if tt.HasText("XiangHe SC Bold") || tt.HasText("补全") {
		t.Fatal("slot details or mode buttons are visible while the panel is collapsed")
	}
	assertSummaryBesideHeader(t, tt.Texts(), "字重槽位", "5 项已自定义", "补字模式")
	assertSummaryBesideHeader(t, tt.Texts(), "补字模式", "追加", "表情字体")
	reveal(t, tt, "字重槽位")
	savePanelShot(t, tt, "gui-panels-collapsed.png")
	a.settings.Languages = []string{"sc", "jp", "latin"}
	a.settings.LangFonts = map[string]FontSelection{
		"sc": {Path: "/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc"},
		"jp": {Path: "/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc"},
	}
	tt.Frame()
	for _, label := range []string{"字重槽位", "补字模式", "表情字体", "阵营字", "运行时空字形"} {
		reveal(t, tt, label)
		if err := tt.Click(label); err != nil {
			t.Fatal(label, err)
		}
		tt.Advance(400 * time.Millisecond)
	}
	if !tt.HasText("XiangHe SC Bold") || !tt.HasText("Nimbus Bold") || !tt.HasText("用自定义粗体 700（人工加粗）") {
		t.Fatalf("expanded slots missing: %v", tt.Texts())
	}
	if !tt.HasText("NotoSansCJK-Regular.ttc") || !tt.HasText("NotoSansCJK-Bold.ttc") || !tt.HasText("用 本语言字体 · 粗体 700") {
		t.Fatalf("language fonts or bindings missing: %v", tt.Texts())
	}
	if tt.HasText("Supermolot") {
		t.Fatal("Russian slots are visible even though Russian is not selected")
	}
	reveal(t, tt, "补全")
	if err := tt.Click("补全"); err != nil {
		t.Fatal(err)
	}
	if a.settings.AtlasModes["sc"] != "complete" || !a.settings.CompleteSC {
		t.Fatalf("complete mode did not stick: %+v complete=%v", a.settings.AtlasModes, a.settings.CompleteSC)
	}
	tt.Frame()
	if a.settings.AtlasModes["sc"] != "complete" || !tt.HasText("再补全该语言的标准字表") {
		t.Fatal("selected completion mode is not still shown")
	}
	reveal(t, tt, "粗体 · XiangHe SC Bold")
	savePanelShot(t, tt, "gui-panels-expanded.png")
}

func assertSummaryBesideHeader(t *testing.T, texts []string, header, summary, next string) {
	t.Helper()
	h, s, n := -1, -1, -1
	for i, text := range texts {
		switch text {
		case header:
			if h < 0 {
				h = i
			}
		case summary:
			if s < 0 {
				s = i
			}
		case next:
			if n < 0 {
				n = i
			}
		}
	}
	if h < 0 || s < 0 || n < 0 || !(h < s && s < n) {
		t.Fatalf("%s summary %q is not on that header (header=%d summary=%d next=%d)", header, summary, h, s, n)
	}
}

func TestSlotSwitchMeansUseCustomFont(t *testing.T) {
	a := readyApp(t, &recordingBackend{requests: make(chan BuildRequest, 1)})
	a.settings.SlotKeep = map[string]bool{"sc.bold": true}
	if *a.usePtr("sc.bold") {
		t.Fatal("a saved keep-original slot loaded as use-custom")
	}
	if !*a.usePtr("sc.regular") {
		t.Fatal("a selected language defaults away from the custom font")
	}
	a.rememberUse("sc.regular", false)
	if !a.settings.SlotKeep["sc.regular"] {
		t.Fatal("switching off did not keep the original font")
	}
	a.rememberUse("sc.bold", true)
	if _, kept := a.settings.SlotKeep["sc.bold"]; kept {
		t.Fatal("switching on still stores keep-original")
	}
}

func TestCompleteSCMigrationShowsTheSelectedMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"ui_locale":"zh-CN","complete_sc":true,"languages":["sc"],"slot_keep":{"sc.bold":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AtlasModes["sc"] != "complete" || !loaded.CompleteSC || !loaded.SlotKeep["sc.bold"] {
		t.Fatalf("migration: %+v", loaded)
	}
	kept := DefaultSettings()
	kept.SlotKeep = map[string]bool{"latin.header": true}
	if err = SaveSettings(path, kept); err != nil {
		t.Fatal(err)
	}
	again, err := LoadSettings(path)
	if err != nil || !again.SlotKeep["latin.header"] || again.AtlasModes["sc"] == "complete" {
		t.Fatalf("slot keep changed meaning: %+v %v", again, err)
	}
}

func TestReplaceModeLoadsAsAppend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"ui_locale":"zh-CN","languages":["sc","tc"],"atlas_modes":{"sc":"replace","tc":"complete"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := loaded.AtlasModes["sc"]; ok || loaded.AtlasModes["tc"] != "complete" || loaded.CompleteSC {
		t.Fatalf("replace was not dropped: %+v complete_sc=%v", loaded.AtlasModes, loaded.CompleteSC)
	}
	a := testApp(t, nil)
	a.settings = loaded
	if got := a.effectiveMode("sc"); got != "append" {
		t.Fatalf("sc mode = %q, want append", got)
	}
	if got := a.effectiveMode("tc"); got != "complete" {
		t.Fatalf("tc mode = %q, want complete", got)
	}
}

func reveal(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for i := 0; i < 30; i++ {
		r, ok := tt.Find(label)
		if ok && r.W > 1 && r.H > 1 && r.Y+r.H < 3100 {
			return
		}
		tt.Advance(40 * time.Millisecond)
	}
	r, ok := tt.Find(label)
	t.Fatalf("%q not revealed ok=%v rect=%+v", label, ok, r)
}

func savePanelShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("HD2_SCREENSHOT_DIR")
	if dir == "" {
		dir = "/opt/cursor/artifacts"
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
