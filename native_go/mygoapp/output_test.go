package mygoapp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionOutputFollowsExecutableNotWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	a, err := newApplication(Options{SessionOnly: true, SettingsPath: filepath.Join(dir, "ignore.json")})
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil || filepath.Dir(a.settings.OutputZIP) != filepath.Dir(exe) || a.settingsPath != "" {
		t.Fatalf("unexpected output %q / settings %q (exe %q, %v)", a.settings.OutputZIP, a.settingsPath, exe, err)
	}
	a.save()
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("session wrote in the launch directory: %v / %v", entries, err)
	}
}

func TestSuggestedOutputRechecksNamesAndKeepsLastExport(t *testing.T) {
	b := &recordingBackend{requests: make(chan BuildRequest, 1)}
	a := readyApp(t, b)
	a.settingsPath = ""
	a.autoOutputDir = t.TempDir()
	if err := a.refreshOutput(); err != nil {
		t.Fatal(err)
	}
	first := a.settings.OutputZIP
	if filepath.Base(first) != "HD2-Custom-Font.zip" {
		t.Fatal(first)
	}
	// Another session takes the suggestion after this UI has opened.
	if err := os.WriteFile(first, []byte("already here"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"HD2-Custom-Font (2).zip", "HD2-Custom-Font (3).zip"}, {"HD2-Custom-Font (3).zip", "HD2-Custom-Font (4).zip"}} {
		a.generate()
		awaitState(t, a, func() bool { return !a.busy })
		got := <-b.requests
		if filepath.Base(got.OutputZIP) != pair[0] || a.settings.LastOutput != got.OutputZIP || filepath.Base(a.settings.OutputZIP) != pair[1] {
			t.Fatalf("wrote %q, last %q, next %q", got.OutputZIP, a.settings.LastOutput, a.settings.OutputZIP)
		}
	}
	if old, err := os.ReadFile(first); err != nil || string(old) != "already here" {
		t.Fatal("occupied name was overwritten")
	}
	picked := filepath.Join(t.TempDir(), "my mod.zip")
	a.setManualOutput(picked)
	a.generate()
	awaitState(t, a, func() bool { return !a.busy })
	if got := <-b.requests; got.OutputZIP != picked || a.settings.OutputZIP != picked || a.settings.LastOutput != picked {
		t.Fatalf("manual output changed: %q / %q / %q", got.OutputZIP, a.settings.OutputZIP, a.settings.LastOutput)
	}
}
