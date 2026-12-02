//go:build windows && amd64 && singleexe

package atlas

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The shipped CLI is used only as a development oracle. The shipping in-process
// generator receives complete font bytes and an unusable helper/work path.
func TestStaticAtlasMatchesReferenceWithoutFiles(t *testing.T) {
	chars := [][]rune{{'?', 'A', '中'}, {'A', 'B', '國'}}
	root := t.TempDir()
	var memory, legacy []Source
	for i, set := range chars {
		data := syntheticTTF(set, 600+uint16(i)*200)
		name := []string{"base", "fallback"}[i]
		path := filepath.Join(root, name+".ttf")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		memory = append(memory, Source{Data: data, Name: name, Charset: set})
		legacy = append(legacy, Source{FontPath: path, Name: name, Charset: set})
	}
	ref, err := generateExternal(context.Background(), legacy, Options{Executable: rawNativeHelper(t), WorkDir: t.TempDir(), Threads: 1, RawPixels: true})
	if err != nil {
		t.Fatal(err)
	}
	absent := filepath.Join(root, "uncreated")
	got, err := Generate(context.Background(), memory, Options{Executable: filepath.Join(absent, "helper.exe"), WorkDir: absent, Threads: 2, RawPixels: true})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Pixels, ref.Pixels) || !reflect.DeepEqual(got.Glyphs, ref.Glyphs) || !reflect.DeepEqual(got.Kerning, ref.Kerning) {
		t.Fatal("glyph metrics, pixels or kerning differ from original generator")
	}
	if _, err = os.Stat(absent); !os.IsNotExist(err) {
		t.Fatal("static renderer touched external workspace", err)
	}
}
