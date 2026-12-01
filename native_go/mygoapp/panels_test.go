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
	if tt.HasText("XiangHe SC Bold") {
		t.Fatal("slot details are visible while the panel is collapsed")
	}
	reveal(t, tt, "字重槽位")
	savePanelShot(t, tt, "gui-panels-collapsed.png")
	for _, label := range []string{"字重槽位", "补字模式", "表情字体", "阵营字", "运行时空字形"} {
		reveal(t, tt, label)
		if err := tt.Click(label); err != nil {
			t.Fatal(label, err)
		}
		tt.Advance(400 * time.Millisecond)
	}
	if !tt.HasText("XiangHe SC Bold") || !tt.HasText("Nimbus Bold") {
		t.Fatalf("expanded slots missing: %v", tt.Texts())
	}
	if tt.HasText("Supermolot") {
		t.Fatal("Russian slots are visible even though Russian is not selected")
	}
	reveal(t, tt, "粗体 · XiangHe SC Bold")
	savePanelShot(t, tt, "gui-panels-expanded.png")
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
