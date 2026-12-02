//go:build windows && amd64

package production

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// NewSession retains explicitly selected font bytes in RAM. It neither reads
// nor migrates an older portable installation's settings or font library.
func NewSession(dir string) (*Backend, error) {
	b, e := New(dir, dir)
	if e != nil {
		return nil, e
	}
	b.sessionFonts = map[string][]byte{}
	return b, nil
}
func fontKey(path string) string {
	abs, e := filepath.Abs(path)
	if e == nil {
		path = abs
	}
	return strings.ToLower(filepath.Clean(path))
}
func (b *Backend) readFont(ctx context.Context, path string) ([]byte, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if b.sessionFonts != nil {
		b.mu.Lock()
		data := b.sessionFonts[fontKey(path)]
		b.mu.Unlock()
		if data != nil {
			return data, nil
		}
	}
	return readSource(ctx, path)
}
func (b *Backend) ForgetFont(path string) {
	if b.sessionFonts != nil {
		b.mu.Lock()
		delete(b.sessionFonts, fontKey(path))
		b.mu.Unlock()
	}
}
func (b *Backend) verifyFont(path string, data []byte) error {
	if b.sessionFonts != nil {
		return nil
	}
	return verifyStoredSource(b.userData, path, data)
}
func (b *Backend) keepFont(ctx context.Context, path string, data []byte) (string, error) {
	if b.sessionFonts == nil {
		return storeFont(ctx, b.userData, path, data)
	}
	p, e := filepath.Abs(path)
	if e != nil {
		return "", e
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if e := ctx.Err(); e != nil {
		return "", e
	}
	b.sessionFonts[fontKey(p)] = data
	return p, nil
}
func (b *Backend) checkOutput(game, path string) error {
	if b.sessionFonts == nil {
		return outsideGame(game, b.userData, path)
	}
	if e := outsideGame(game, path); e != nil {
		return e
	}
	if _, e := os.Lstat(path); e == nil {
		return errors.New("output ZIP already exists; choose a new file name / 输出 ZIP 已存在，请另选文件名")
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	return nil
}
