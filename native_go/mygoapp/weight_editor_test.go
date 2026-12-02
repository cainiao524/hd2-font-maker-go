package mygoapp

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func clickEditor(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("%s: %v", label, err)
	}
	tt.Advance(400 * time.Millisecond)
}

func TestLanguageEditorBrowsesOneGroupWithoutChangingScope(t *testing.T) {
	a := readyApp(t, &recordingBackend{requests: make(chan BuildRequest, 1)})
	a.settings.Locale = "zh-CN"
	a.settings.Languages = slices.Clone(gameLanguages)
	a.groupScope = "sc"
	tt := ui.NewTester(a.view, 1140, 1950)
	if !tt.HasText("已选 6 / 6 组") || a.slotSummary() != "沿用字重分配" {
		t.Fatal("default scope shown as a manual override")
	}
	clickEditor(t, tt, "字重槽位")
	if !tt.HasText("XiangHe SC Bold") || !tt.HasText("Ying Hei PRC W5") || tt.HasText("Nimbus Bold") || tt.HasText("Yoon Gothic") {
		t.Fatal("expanded slot list should contain only the active Chinese group")
	}
	if output := os.Getenv("HD2_MYGO_SCREENSHOTS"); output != "" {
		savePNG(t, filepath.Join(output, "compact-language-weights.png"), tt.Image())
	}
	clickEditor(t, tt, "标题 · XiangHe SC Bold · 字重槽位")
	clickEditor(t, tt, "保持原版")
	if !a.slotIsKeep("sc.bold") || a.slotSummary() != "1 组单独设置" {
		t.Fatalf("keep not reflected in summary: %s", a.slotSummary())
	}
	// Exercise the editor selector separately from the identically named
	// export-scope checkboxes.
	panel := ui.NewTester(func(c *ui.Context) { a.groupEditor(c); a.advancedPanels(c) }, 540, 1450)
	clickEditor(t, panel, "应用到 · 字体应用")
	clickEditor(t, panel, "日语")
	clickEditor(t, panel, "字重槽位")
	if !panel.HasText("MOT-Folk Pro B") || panel.HasText("XiangHe SC Bold") || !slices.Equal(a.settings.Languages, gameLanguages) {
		t.Fatal("browsing edited scope or showed another group")
	}
	clickEditor(t, panel, "标题 · MOT-Folk Pro B · 字重槽位")
	clickEditor(t, panel, "中等 500")
	if a.settings.SlotBind["jp.bold"] != "500" || !a.settings.SlotKeep["sc.bold"] || a.slotSummary() != "2 组单独设置" {
		t.Fatal("change touched the wrong group")
	}
	clickEditor(t, panel, "应用到 · 字体应用")
	clickEditor(t, panel, "简体中文")
	clickEditor(t, panel, "字重槽位")
	clickEditor(t, panel, "标题 · XiangHe SC Bold · 字重槽位")
	clickEditor(t, panel, "自动")
	if a.slotIsKeep("sc.bold") || !maps.Equal(a.settings.SlotBind, map[string]string{"jp.bold": "500"}) {
		t.Fatal("changing one group cleared another override")
	}
	a.settings.Languages = []string{"ko"}
	panel.Frame()
	clickEditor(t, panel, "应用到 · 字体应用")
	clickEditor(t, panel, "韩语")
	clickEditor(t, panel, "字重槽位")
	if !panel.HasText("Yoon Gothic 730") || !panel.HasText("按原版字体字重") || panel.HasText("MOT-Folk Pro B") || a.groupScope != "ko" {
		t.Fatal("editor did not follow remaining enabled group")
	}
	a.settings.Languages = nil
	panel.Frame()
	if panel.HasText("Yoon Gothic 730") || a.groupScope != "" || a.slotSummary() != a.t("preset.none") {
		t.Fatal("empty scope still shows old slots")
	}
	a.settings.Languages = []string{"sc", "jp"}
	a.groupScope = "sc"
	panel.Frame()
	clickEditor(t, panel, "补字模式")
	clickEditor(t, panel, "补字模式 · 编辑语言")
	clickEditor(t, panel, "日语")
	clickEditor(t, panel, "补全")
	if a.groupScope != "sc" || a.modeLanguage != "jp" || a.settings.AtlasModes["jp"] != "complete" || a.settings.AtlasModes["sc"] != "" {
		t.Fatal("atlas mode editor changed another language or the slot editor")
	}
}

func TestSearchLargeFaceListAndChangeOnlyTitleRow(t *testing.T) {
	b := batchBackend()
	a := testApp(t, b)
	a.settings.Locale = "zh-CN"
	body := FontInfo{Path: "5.otf", Faces: []FontFace{{Name: "Body", Style: FaceStyle{Family: "Body", Weight: 500, Width: 5}}}}
	title := FontInfo{Path: "PingFang.ttc"}
	for i := 0; i < 37; i++ {
		name := fmt.Sprintf("Other %02d", i)
		if i == 3 {
			name = "PingFang SC Regular"
		}
		if i == 10 {
			name = "PingFang HK Regular"
		}
		if i == 22 {
			name = "PingFang SC Medium"
		}
		font := FontFace{Index: i, Name: name, Style: FaceStyle{Family: name, Weight: 400, Width: 5}}
		title.Faces = append(title.Faces, font)
	}
	b.infos[body.Path], b.infos[title.Path] = body, title
	a.inspectFonts([]string{body.Path, title.Path})
	awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
	a.settings.Font.WeightFaces = map[int]int{400: 0, 500: 0}
	a.settings.Font.RawWeights = map[int]bool{500: true}
	a.settings.SlotBind = map[string]string{"sc.bold": "700"}
	tt := ui.NewTester(func(c *ui.Context) { a.weightSources(c) }, 430, 650)
	if tt.HasText("输入 SC、HK") || !tt.HasText("粗体 700") || !tt.HasText("中等 500") {
		t.Fatal("inactive weight editors were not compact")
	}
	clickEditor(t, tt, "粗体 700")
	clickEditor(t, tt, "粗体 700 · 各字重使用的字体")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("SC")
	if !tt.HasText("PingFang SC Regular") || !tt.HasText("PingFang SC Medium") || tt.HasText("PingFang HK Regular") {
		t.Fatalf("unfiltered face list: %v", tt.Texts())
	}
	if _, ok := a.settings.Font.WeightFaces[700]; ok {
		t.Fatal("typing committed a font")
	}
	clickEditor(t, tt, "PingFang SC Regular")
	awaitState(t, a, func() bool { return !a.previewBusy })
	tt.Frame()
	if a.weightRows()[2].Source != "PingFang SC Regular" || a.weightRows()[2].Kind != "synthetic" || a.settings.Font.WeightFaces[700] != 4 {
		t.Fatalf("wrong font after filtering: %+v", a.weightRows()[2])
	}
	clickEditor(t, tt, "粗体 · 自动适配")
	clickEditor(t, tt, "原样")
	awaitState(t, a, func() bool { return !a.previewBusy })
	tt.Frame()
	if a.weightRows()[2].Kind != "native" || !maps.Equal(a.settings.Font.RawWeights, map[int]bool{500: true, 700: true}) || !maps.Equal(a.settings.SlotBind, map[string]string{"sc.bold": "700"}) {
		t.Fatal("mode edit changed another tier or slot")
	}
	clickEditor(t, tt, "中等 500")
	if a.weightEdit != 500 || tt.HasText("粗体 700 · 各字重使用的字体") {
		t.Fatal("more than one editor expanded")
	}
	clickEditor(t, tt, "中等 500 · 各字重使用的字体")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("not-a-face")
	tt.Key(0, ui.KeyEscape)
	if !maps.Equal(a.settings.Font.WeightFaces, map[int]int{400: 0, 500: 0, 700: 4}) {
		t.Fatal("unmatched search changed pins")
	}
	a.save()
	saved, err := LoadSettings(a.settingsPath)
	if err != nil || !reflect.DeepEqual(saved.Font, a.settings.Font) {
		t.Fatalf("selected title lost on save: %v", err)
	}
}

func TestSlotEditorDoesNotRewriteHiddenLegacyChoices(t *testing.T) {
	a := readyApp(t, &recordingBackend{requests: make(chan BuildRequest, 1)})
	a.settings.Locale = "zh-CN"
	a.settings.Languages = []string{"sc"}
	a.settings.MatchWeights = false
	a.settings.SlotBind = map[string]string{"sc.bold": "face:0", "sc.regular": "500"}
	a.settings.LangFonts = map[string]FontSelection{"sc": {Path: "legacy.ttc", Family: []FamilyFace{{Path: "legacy.ttc", Name: "Chosen face", FaceIndex: 1}}}}
	a.openSlots = true
	a.groupScope = "sc"
	tt := ui.NewTester(func(c *ui.Context) { a.groupEditor(c) }, 530, 900)
	tt.Advance(400 * time.Millisecond)
	if !tt.HasText("Chosen face") || !tt.HasText("中等 500") || !strings.Contains(a.slotSourceLabel("sc.bold"), "Chosen face") || !maps.Equal(a.settings.SlotBind, map[string]string{"sc.bold": "face:0", "sc.regular": "500"}) {
		t.Fatalf("browsing lost legacy choices: %v", tt.Texts())
	}
}
