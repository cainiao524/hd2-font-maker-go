package mygoapp

import (
	"fmt"
	"os"
	"path/filepath"
)

// NextOutputZIP suggests a new mod ZIP beside the executable. Only the writer
// reserves the name, with O_EXCL, when it has a package ready to write.
func NextOutputZIP(exeDir string) (string, error) {
	for i := 1; ; i++ {
		name := "HD2-Custom-Font.zip"
		if i > 1 {
			name = fmt.Sprintf("HD2-Custom-Font (%d).zip", i)
		}
		p := filepath.Join(exeDir, name)
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			return p, nil
		} else if err != nil {
			return "", err
		}
	}
}

func (a *application) refreshOutput() error {
	if a.autoOutputDir == "" {
		return nil
	}
	p, err := NextOutputZIP(a.autoOutputDir)
	if err == nil {
		a.settings.OutputZIP = p
	}
	return err
}

func (a *application) setManualOutput(p string) {
	a.autoOutputDir = ""
	a.settings.OutputZIP = p
	a.changed(false)
}
