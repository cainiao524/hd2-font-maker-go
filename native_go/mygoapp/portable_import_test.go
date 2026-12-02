package mygoapp

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestExplicitAddRecoversMissingSavedBaseAndRemapsRows(t *testing.T) {
	for _, same := range []bool{true, false} {
		t.Run(fmt.Sprint("same-content=", same), func(t *testing.T) {
			b := batchBackend()
			cache := func(ch, name string) string { return filepath.Join("portable", "Fonts", strings.Repeat(ch, 64), name) }
			body, title := cache("a", "old.otf"), cache("b", "title.ttf")
			for _, path := range []string{body, title} {
				face := FontFace{Style: FaceStyle{Family: filepath.Base(path), Weight: 500, Width: 5}}
				b.infos[path] = FontInfo{Path: path, Faces: []FontFace{face}}
			}
			a := testApp(t, b)
			a.inspectFonts([]string{body, title})
			awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
			a.settings.Font.WeightFaces = map[int]int{400: 0, 500: -1, 700: 1}
			a.settings.Font.RawWeights = map[int]bool{400: true, 700: true}
			a.settings.Font.SingleFontWeight = 700
			a.save()
			before := a.settings.Font
			b.faults = map[string]error{body: &os.PathError{Op: "open", Path: body, Err: os.ErrNotExist}}
			restarted, err := newApplication(Options{Backend: b, SettingsPath: a.settingsPath})
			if err != nil {
				t.Fatal(err)
			}
			defer close(restarted.closed)
			restarted.inspectFont(body)
			awaitState(t, restarted, func() bool { return !restarted.busy })
			if restarted.errorKey == "" || !reflect.DeepEqual(before, restarted.settings.Font) {
				t.Fatal("startup lost the missing selection or hid the error")
			}
			hash := "c"
			if same {
				hash = "a"
			}
			picked := b.infos[body]
			picked.Path = cache(hash, "new.otf")
			b.infos["downloads/new.otf"] = picked
			restarted.addFonts([]string{"downloads/new.otf"})
			awaitState(t, restarted, func() bool { return !restarted.busy && !restarted.previewBusy })
			got := restarted.settings.Font
			if restarted.errorKey != "" || len(got.Family) != 1 || restarted.weightRows()[2].Source != "title.ttf" || !got.RawWeights[700] {
				t.Fatalf("title source or mode lost: %+v; %s", got, restarted.errorDetail)
			}
			if same {
				if !slices.Equal(got.SelectedFiles, []string{picked.Path, title}) || !reflect.DeepEqual(got.WeightFaces, before.WeightFaces) || !reflect.DeepEqual(got.RawWeights, before.RawWeights) || got.SingleFontWeight != 700 {
					t.Fatalf("renamed base was not restored: %+v", got)
				}
			} else if !slices.Equal(got.SelectedFiles, []string{title, picked.Path}) || !reflect.DeepEqual(got.WeightFaces, map[int]int{700: 0}) || len(got.RawWeights) != 1 || got.SingleFontWeight != 0 {
				t.Fatalf("missing base settings attached to a different face: %+v", got)
			}
		})
	}
}

func TestAppendFailureKeepsActiveBatch(t *testing.T) {
	for _, fault := range []string{"missing-new", "explicit-old", "denied-old", "cache-write", "cancel"} {
		t.Run(fault, func(t *testing.T) {
			b := batchBackend()
			a := testApp(t, b)
			a.inspectFonts([]string{"weight-400.ttf", "weight-500.ttf"})
			awaitState(t, a, func() bool { return !a.busy && !a.previewBusy })
			before, preview := a.settings.Font, a.preview
			base := before.Path
			missing := func(p string) error { return &os.PathError{Op: "open", Path: p, Err: os.ErrNotExist} }
			b.faults = map[string]error{base: missing(base), "unavailable.ttf": missing("unavailable.ttf")}
			picked := []string{"weight-700.ttf"}
			switch fault {
			case "missing-new":
				picked = append(picked, "unavailable.ttf")
			case "explicit-old":
				picked = append(picked, base)
			case "denied-old":
				b.faults[base] = &os.PathError{Op: "open", Path: base, Err: os.ErrPermission}
			case "cache-write":
				b.faults[base] = &os.PathError{Op: "open", Path: "cache/font.pending", Err: os.ErrNotExist}
			case "cancel":
				b.blocked, b.entered = picked[0], make(chan struct{})
			}
			a.addFonts(picked)
			if fault == "cancel" {
				select {
				case <-b.entered:
				case <-time.After(5 * time.Second):
					t.Fatal("new import did not start")
				}
				a.cancelWork()
			}
			awaitState(t, a, func() bool { return !a.busy })
			if !reflect.DeepEqual(a.settings.Font, before) || a.facesPath != base || a.preview != preview || len(a.importedFonts) != 2 {
				t.Fatalf("partially applied append: %+v", a.settings.Font)
			}
			if fault == "cancel" && a.statusKey != "native.cancelled" || fault != "cancel" && a.errorKey != "error.font_read" {
				t.Fatalf("unexpected outcome: %s %s", a.statusKey, a.errorDetail)
			}
		})
	}
}

func TestPortableMoveOnlyRedirectsDefaultOutput(t *testing.T) {
	oldData, newData := filepath.Join(t.TempDir(), "old", "UserData"), filepath.Join(t.TempDir(), "new", "UserData")
	s := DefaultSettings()
	s.Font.Path = filepath.Join(oldData, "Fonts", strings.Repeat("a", 64), "body.otf")
	for _, prev := range []string{filepath.Join(oldData, "HD2-Custom-Font.zip"), filepath.Join(oldData, "MyMod.zip"), filepath.Join(t.TempDir(), "HD2-Custom-Font.zip")} {
		path := filepath.Join(newData, "mygo-settings.json")
		s.OutputZIP = prev
		if err := SaveSettings(path, s); err != nil {
			t.Fatal(err)
		}
		got, err := LoadSettings(path)
		if err != nil {
			t.Fatal(err)
		}
		want := prev
		if prev == filepath.Join(oldData, "HD2-Custom-Font.zip") {
			want = filepath.Join(newData, "HD2-Custom-Font.zip")
		}
		if got.OutputZIP != want || got.Font.Path != s.Font.Path {
			t.Fatalf("relocated without inspection: %+v", got)
		}
	}
}
