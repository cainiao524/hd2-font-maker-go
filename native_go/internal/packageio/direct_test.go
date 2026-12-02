package packageio

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDirectZIPCreatesOnlyRequestedPathAndPreservesExisting(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "成品.zip")
	never := filepath.Join(root, "no-staging")
	files := []File{{Name: "Fonts/data", Data: bytes.Repeat([]byte("payload"), 10000)}, {Name: "manifest.json", Data: []byte("{}")}}
	ctx, cancel := context.WithCancel(context.Background())
	_, e := WriteDirect(ctx, files, target, Options{Level: 1, WorkDir: never, Progress: func(Progress) { cancel() }})
	if !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	empty, e := os.ReadDir(root)
	if e != nil || len(empty) != 0 {
		t.Fatal("cancel left files", empty, e)
	}
	a, e := WriteDirect(context.Background(), files, target, Options{Level: 1, WorkDir: never})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = WriteDirect(context.Background(), nil, target, Options{}); !errors.Is(e, os.ErrExist) {
		t.Fatal("accepted existing path", e)
	}
	b, e := VerifyZIP(context.Background(), target, a.Members)
	if e != nil || a.SHA256 != b.SHA256 {
		t.Fatal("prior output changed", e)
	}
	left, e := os.ReadDir(root)
	if e != nil || len(left) != 1 || left[0].Name() != "成品.zip" {
		t.Fatal(left, e)
	}
}
