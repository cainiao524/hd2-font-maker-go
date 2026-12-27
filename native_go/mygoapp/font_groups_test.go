package mygoapp

import (
	"context"
	"encoding/json"
	"image"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestBodyTitleGroupEditsAreIsolatedAndPortable(t *testing.T) {
	b := batchBackend()
	a := testApp(t, b)
	a.settings.Locale = "zh-CN"
	a.settings.Languages = slices.Clone(gameLanguages)
	for _, name := range []string{"A", "B", "C", "D"} {
		p := name + ".ttf"
		b.infos[p] = FontInfo{Path: p, Faces: []FontFace{{Name: name, Style: FaceStyle{Family: name, Weight: 500, Width: 5}}}}
	}
	a.inspectFonts([]string{"A.ttf", "B.ttf", "C.ttf", "D.ttf"})
	awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
	tt := ui.NewTester(func(c *ui.Context) { a.groupEditor(c) }, 515, 940)
	choose := func(label, value string) { clickEditor(t, tt, label); clickEditor(t, tt, value) }
	const body, title = " · 正文（400 / 500）", " · 标题（700）"
	choose("全部语言"+body, "A")
	choose("全部语言"+title, "B")
	if !maps.Equal(a.settings.Font.WeightFaces, map[int]int{400: 0, 500: 0, 700: 1}) {
		t.Fatal("global pair pins", a.settings.Font)
	}
	choose("简体中文"+body, "C")
	choose("简体中文"+title, "D")
	choose("简体中文"+title, "→ 原样")
	if r := a.groupRows("sc"); r[400].face.Path != "C.ttf" || r[500].face.Path != "C.ttf" || r[700].face.Path != "D.ttf" || !r[700].raw {
		t.Fatal("SC group", r)
	}
	choose("日语"+body, "D")
	choose("日语"+title, "B")
	if r := a.groupRows("jp"); r[500].face.Path != "D.ttf" || r[700].face.Path != "B.ttf" || r[700].raw {
		t.Fatal("JP group", r)
	}
	for _, lang := range []string{"tc", "ru", "latin", "ko"} {
		if r := a.groupRows(lang); r[400].face.Path != "A.ttf" || r[500].face.Path != "A.ttf" || r[700].face.Path != "B.ttf" {
			t.Fatal(lang, r)
		}
	}
	a.save()
	saved, err := LoadSettings(a.settingsPath)
	if err != nil || !reflect.DeepEqual(saved.BuildRequest, a.settings.BuildRequest) {
		t.Fatal("restart lost groups:", err)
	}
	clickEditor(t, tt, "字重槽位")
	choose("字重槽位 · 编辑语言", "简体中文")
	choose("标题 · XiangHe SC Bold · 字重槽位", "↳ A")
	if req, ok := a.previewForSelection(); !ok || req.Font.Path != "A.ttf" || req.SourceIndex != 1 || req.SourceRaw || req.Weight != 700 {
		t.Fatal("direct face lost to language group", req)
	}
	choose("标题 · XiangHe SC Bold · 自动适配", "原样")
	if req, _ := a.previewForSelection(); !req.SourceRaw {
		t.Fatal("direct raw did not preview")
	}
	choose("标题 · XiangHe SC Bold · 字重槽位", "自动")
	if req, _ := a.previewForSelection(); req.Font.Path != "C.ttf" || req.Font.Family[0].Path != "D.ttf" || !req.Font.RawWeights[700] {
		t.Fatal("automatic did not restore group", req)
	}
	// Removing a file the SC title used recovers using its own surviving body.
	a.removeFontFile("D.ttf")
	awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
	if r := a.groupRows("sc"); r[700].face.Path != "C.ttf" || r[400].face.Path != "C.ttf" {
		t.Fatal("removed group face or redundant mode survived", r)
	}
	tt.Frame()
	choose("简体中文"+body, "A · 自动")
	choose("简体中文"+title, "B · 自动")
	if a.langPath("sc") != "" || a.langPath("jp") == "" || !slices.Equal(a.settings.Languages, gameLanguages) {
		t.Fatal("group reset changed other languages")
	}
}

func TestSlotPageComparisonAndKoreanWeights(t *testing.T) {
	b := &gamePreviewBackend{}
	a := readyApp(t, b)
	a.settings.Languages = []string{"ko", "sc"}
	a.settings.Locale = "zh-CN"
	a.compare = true
	a.settings.Font.Family = []FamilyFace{{Path: "title.ttf", Style: FaceStyle{Weight: 500}}}
	a.settings.Font.WeightFaces = map[int]int{500: 0, 700: 1}
	a.previewSlot = "ko.yoon"
	a.settings.SlotBind = map[string]string{"ko.yoon": "adapt:1"}
	if _, ok := a.previewForSelection(); ok || a.previewHint != "preview.need_original" {
		t.Fatal("guessed Korean original weight")
	}
	a.settings.SlotBind["ko.yoon"] = "raw:1"
	if req, ok := a.previewForSelection(); !ok || !req.SourceRaw {
		t.Fatal("raw Korean should not require original")
	}
	a.settings.SlotBind["sc.bold"] = "keep"
	a.previewSlot = "sc.bold"
	a.gameFonts = []GameFont{{ID: "yoon", Name: "Korean medium", Slots: []string{"ko.yoon"}, Weight: 500}}
	if _, ok := a.previewForSelection(); ok || a.previewHint != "preview.no_original" {
		t.Fatal("missing kept original was substituted")
	}
	a.gameFonts = append(a.gameFonts, GameFont{ID: "sc-title", Name: "XiangHe", Slots: []string{"sc.bold"}, Weight: 700})
	a.selectSlotPreview("sc.bold")
	awaitState(t, a, func() bool { return !a.previewBusy && !a.gamePreviewBusy })
	if a.gameFontID != "sc-title" || a.previewFaceName != "XiangHe" || a.preview == nil || a.gamePreview == nil {
		t.Fatal("kept slot did not compare its actual original")
	}
	a.settings.SlotBind["ko.yoon"] = "adapt:1"
	a.selectSlotPreview("ko.yoon")
	awaitState(t, a, func() bool { return !a.previewBusy && !a.gamePreviewBusy })
	if req, _ := a.previewForSelection(); req.SourceIndex != 2 || req.Weight != 500 || a.gameFontID != "yoon" {
		t.Fatal("Korean slot did not use original weight", req)
	}
	before, _ := json.Marshal(a.settings.BuildRequest)
	tt := ui.NewTester(func(c *ui.Context) { a.toolbar(c) }, 1100, 250)
	clickEditor(t, tt, "下一页样文")
	awaitState(t, a, func() bool { return !a.previewBusy && !a.gamePreviewBusy })
	page := samplePages(a.settings.PreviewText)[1]
	if a.samplePage != 1 {
		t.Fatal("next page not selected")
	}
	b.previewMu.Lock()
	last := slices.Clone(b.previewRequests[len(b.previewRequests)-2:])
	b.previewMu.Unlock()
	for _, req := range last {
		if req.Text != page {
			t.Fatal("different comparison pages")
		}
	}
	a.selectGlobalPreview(400)
	awaitState(t, a, func() bool { return !a.previewBusy && !a.gamePreviewBusy })
	after, _ := json.Marshal(a.settings.BuildRequest)
	if a.previewSlot != "" || a.previewGroup != "" || a.previewWeight != 400 || string(before) != string(after) {
		t.Fatal("browsing changed export")
	}
}

func TestSharedWesternScopeIsVisibleAndEditableWithoutSelectingRussian(t *testing.T) {
	a := readyApp(t, &gamePreviewBackend{})
	a.settings.Locale = "zh-CN"
	a.settings.Languages = []string{"tc"}
	tt := ui.NewTester(func(c *ui.Context) { a.groupStep(c); a.groupEditor(c) }, 520, 1150)
	if !tt.HasText("实际输出也包含共用图集") || !slices.Contains(a.appliedGroups(), "latin") || slices.Contains(a.appliedGroups(), "ru") {
		t.Fatal("Traditional Chinese's actual scope hidden", tt.Texts())
	}
	clickEditor(t, tt, "字重槽位")
	clickEditor(t, tt, "字重槽位 · 编辑语言")
	clickEditor(t, tt, "英语 / 西文共用")
	if a.groupScope != "latin" || !slices.Equal(a.settings.Languages, []string{"tc"}) {
		t.Fatal("editing shared slots changed export checkboxes")
	}
	if !tt.HasText("Nimbus Bold") || !tt.HasText("FSSinclair-Medium") {
		t.Fatal("shared slots not shown")
	}
	a.settings.Languages = []string{"sc"}
	tt.Frame()
	if tt.HasText("实际输出也包含共用图集") || slices.Contains(a.appliedGroups(), "latin") || a.groupScope != "sc" {
		t.Fatal("Simplified incorrectly inherits Western")
	}
}

type delayedSlotPreview struct {
	recordingBackend
	started chan struct{}
	release chan struct{}
	posted  chan struct{}
}

func (b *delayedSlotPreview) Preview(_ context.Context, req PreviewRequest) (PreviewResult, error) {
	name := "body"
	if req.Weight == 700 {
		close(b.started)
		<-b.release
		name = "stale-title"
		defer close(b.posted)
	}
	return PreviewResult{Image: image.NewRGBA(image.Rect(0, 0, 2, 2)), FaceName: name}, nil
}
func TestLateSlotPreviewCannotOverwriteNewSelection(t *testing.T) {
	b := &delayedSlotPreview{started: make(chan struct{}), release: make(chan struct{}), posted: make(chan struct{})}
	a := readyApp(t, b)
	a.selectSlotPreview("sc.bold")
	select {
	case <-b.started:
	case <-time.After(2 * time.Second):
		t.Fatal("no title request")
	}
	a.selectSlotPreview("sc.regular")
	awaitState(t, a, func() bool { return !a.previewBusy })
	close(b.release)
	<-b.posted
	select {
	case fn := <-a.events:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("no late completion")
	}
	if a.previewFaceName != "body" || a.previewSlot != "sc.regular" {
		t.Fatal("late preview overwrote body", a.previewFaceName)
	}
}
