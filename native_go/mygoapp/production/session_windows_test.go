//go:build windows && amd64

package production

import (
	"bytes"
	"context"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"hd2font/native/mygoapp"
	"os"
	"path/filepath"
	"testing"
)

func TestSessionImportPreviewAndRefreshWithoutSidecars(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "single")
	if e := os.Mkdir(root, 0700); e != nil {
		t.Fatal(e)
	}
	b, e := NewSession(root)
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	ctx := context.Background()
	p := fontFile(t, goregular.TTF, "字体.ttf")
	if _, e = b.InspectFont(ctx, p); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(p, gobold.TTF, 0600); e != nil {
		t.Fatal(e)
	}
	b.deps.preview = func(_ context.Context, data []byte, _ mygoapp.PreviewRequest) (mygoapp.PreviewResult, error) {
		if !bytes.Equal(data, goregular.TTF) {
			t.Fatal("import changed silently")
		}
		return mygoapp.PreviewResult{}, nil
	}
	if _, e = b.Preview(ctx, mygoapp.PreviewRequest{Font: mygoapp.FontSelection{Path: p}}); e != nil {
		t.Fatal(e)
	}
	if _, e = b.InspectFont(ctx, p); e != nil {
		t.Fatal(e)
	}
	data, e := b.readFont(ctx, p)
	if e != nil || !bytes.Equal(data, gobold.TTF) {
		t.Fatal("explicit re-import failed to refresh")
	}
	b.ForgetFont(p)
	if len(b.sessionFonts) != 0 {
		t.Fatal("removed font retained")
	}
	entries, e := os.ReadDir(root)
	if e != nil || len(entries) != 0 {
		t.Fatal("unexpected sidecars", entries, e)
	}
}
