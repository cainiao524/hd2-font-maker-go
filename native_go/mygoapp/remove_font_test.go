package mygoapp

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Exercise the actual text button (layout and hit testing), save, restart,
// preview and build dispatch, including a TTC with many choices in the menu.
func TestRemoveCollectionFromFontListAndClearLast(t *testing.T) {
	b := batchBackend()
	a := readyApp(t, b)
	a.settings.Locale = "zh-CN"
	dir := t.TempDir()
	body, title := filepath.Join(dir, "5.otf"), filepath.Join(dir, "PingFang.ttc")
	bytesByPath := map[string][]byte{}
	for _, path := range []string{body, title} {
		data := []byte(filepath.Base(path))
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		bytesByPath[path] = data
		info := FontInfo{Path: path}
		count := 1
		if path == title {
			count = 37
		}
		for i := 0; i < count; i++ {
			name := fmt.Sprintf("%s %d", filepath.Base(path), i)
			info.Faces = append(info.Faces, FontFace{Index: i, Name: name, Style: FaceStyle{Family: name, Weight: 500, Width: 5}})
		}
		b.infos[path] = info
	}
	a.inspectFonts([]string{body, title})
	awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
	a.settings.Font.WeightFaces = map[int]int{400: 14, 500: 0, 700: 23}
	a.settings.Font.RawWeights = map[int]bool{400: true, 500: true, 700: true}
	a.settings.SlotBind = map[string]string{"sc.bold": "face:13", "sc.regular": "500", "jp.bold": "keep"}
	a.settings.ModName = "My own name"
	tt := ui.NewTester(a.view, 1140, 1300)
	if !tt.HasText("已导入字体 (2)") || !tt.HasText("PingFang.ttc") {
		t.Fatal("collection not listed by filename")
	}
	if err := tt.Click("移除 PingFang.ttc"); err != nil {
		t.Fatal(err)
	}
	awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
	tt.Frame()
	if tt.HasText("PingFang.ttc") || !tt.HasText("已导入字体 (1)") || a.preview == nil || !a.fontReady() {
		t.Fatal("collection still present or remaining font unusable")
	}
	font := a.settings.Font
	if font.Path != body || len(font.Family) != 0 || len(font.SelectedFiles) != 0 || !maps.Equal(font.WeightFaces, map[int]int{500: 0}) || !maps.Equal(font.RawWeights, map[int]bool{500: true}) {
		t.Fatalf("removed collection is still assigned: %+v", font)
	}
	if !maps.Equal(a.settings.SlotBind, map[string]string{"sc.regular": "500", "jp.bold": "keep"}) {
		t.Fatalf("role binding not remapped: %v", a.settings.SlotBind)
	}
	a.generate()
	req := <-b.requests
	awaitState(t, a, func() bool { return !a.busy })
	if !reflect.DeepEqual(req.Font, font) || req.ModName != "My own name" {
		t.Fatal("build received stale selection")
	}
	saved, err := LoadSettings(a.settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	restarted := testApp(t, b)
	restarted.settings = saved
	restarted.inspectFont(saved.Font.Path)
	awaitState(t, restarted, func() bool { return !restarted.busy && !restarted.previewBusy })
	if !reflect.DeepEqual(restarted.settings.Font, font) || restarted.preview == nil {
		t.Fatal("restart changed remaining source or mode")
	}
	ui2 := ui.NewTester(restarted.view, 1140, 1300)
	if err := ui2.Click("移除 5.otf"); err != nil {
		t.Fatal(err)
	}
	if restarted.fontReady() || restarted.preview != nil || restarted.settings.Font.Path != "" || len(restarted.importedFonts) != 0 || restarted.statusKey != "status.initial" {
		t.Fatal("last removal left an active font")
	}
	empty, err := LoadSettings(restarted.settingsPath)
	if err != nil || !reflect.DeepEqual(empty.Font, FontSelection{}) || empty.ModName != saved.ModName || empty.GameFolder != saved.GameFolder || !slices.Equal(empty.Languages, saved.Languages) || empty.OutputZIP != saved.OutputZIP {
		t.Fatalf("last removal not isolated or persisted: %+v, %v", empty, err)
	}
	for path, data := range bytesByPath {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("removed source bytes changed: %s", path)
		}
	}
	restarted.addFonts([]string{title})
	awaitState(t, restarted, func() bool { return !restarted.busy && !restarted.previewBusy })
	if restarted.settings.Font.Path != title || len(restarted.settings.Font.Family) != 36 {
		t.Fatal("could not re-add after clearing last font")
	}
}

func TestRemovePrimaryPreservesRemainingFaceBindings(t *testing.T) {
	b := batchBackend()
	a := testApp(t, b)
	paths := []string{"first.ttf", "second.ttc", "third.ttf"}
	for i, p := range paths {
		info := FontInfo{Path: p}
		for j := 0; j < []int{1, 2, 1}[i]; j++ {
			info.Faces = append(info.Faces, FontFace{Index: j, Style: FaceStyle{Family: p, Subfamily: fmt.Sprint(j), Weight: 500, Width: 5}})
		}
		b.infos[p] = info
	}
	a.inspectFonts(paths)
	awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
	a.settings.Font.WeightFaces = map[int]int{400: 0, 500: 2, 700: 3}
	a.settings.Font.RawWeights = map[int]bool{400: true, 500: true, 700: true}
	a.settings.SlotBind = map[string]string{"sc.regular": "face:1", "sc.bold": "face:2", "tc.regular": "face:0", "jp.bold": "face:6", "ko.yoon": "face:0"}
	a.settings.LangFonts = map[string]FontSelection{"ko": {Path: "separate.ttf"}}
	a.removeFontFile(paths[0])
	awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
	f := a.settings.Font
	if !slices.Equal(f.SelectedFiles, paths[1:]) || f.Path != paths[1] || len(f.Family) != 2 || !maps.Equal(f.WeightFaces, map[int]int{500: 1, 700: 2}) || !maps.Equal(f.RawWeights, map[int]bool{500: true, 700: true}) || a.facesPath != paths[1] {
		t.Fatalf("surviving assignments changed: %+v", f)
	}
	if want := map[string]string{"sc.regular": "face:0", "sc.bold": "face:1", "tc.regular": "face:2", "ko.yoon": "face:0"}; !maps.Equal(a.settings.SlotBind, want) {
		t.Fatalf("role bindings = %v, want %v", a.settings.SlotBind, want)
	}
}

func TestRemoveMissingSavedFileFromImportScreen(t *testing.T) {
	b := batchBackend()
	a := testApp(t, b)
	remain := b.infos["weight-500.ttf"].Path
	lost := "unavailable.ttf"
	a.settings.Font = FontSelection{Path: lost, SelectedFiles: []string{lost, remain}, Family: []FamilyFace{candidate(remain, b.infos[remain].Faces[0])}}
	a.fontDraft = lost
	a.inspectFont(lost)
	awaitState(t, a, func() bool { return !a.busy })
	if a.fontReady() || a.errorKey == "" {
		t.Fatal("fixture should fail startup")
	}
	tt := ui.NewTester(a.view, 1140, 1300)
	if err := tt.Click("Remove unavailable.ttf"); err != nil {
		t.Fatal(err)
	}
	awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
	if !a.fontReady() || a.errorKey != "" || a.settings.Font.Path != remain || len(a.settings.Font.Family) != 0 {
		t.Fatalf("did not recover after removing missing source: %+v %s", a.settings.Font, a.errorDetail)
	}
}

func TestReplaceAndRemoveKeepSingleFaceAdaptation(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(fmt.Sprint("replace=", replace), func(t *testing.T) {
			b := batchBackend()
			a := testApp(t, b)
			a.inspectFonts([]string{"weight-400.ttf", "weight-500.ttf"})
			awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
			initial := a.settings.Font
			a.settings.Font.WeightFaces = map[int]int{400: 0, 500: 1, 700: 0}
			a.settings.Font.RawWeights = map[int]bool{400: true}
			if replace {
				a.inspectFonts([]string{initial.Path})
			} else {
				a.removeFontFile(initial.Family[0].Path)
			}
			awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
			rows := a.weightRows()
			if rows[0].Kind != "native" || rows[2].Kind != "synthetic" {
				t.Fatalf("remaining font changed mode: %+v", rows)
			}
		})
	}
}
