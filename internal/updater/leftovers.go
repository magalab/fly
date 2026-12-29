package updater

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const leftoverAge = time.Hour

var leftoverEntries = map[string]bool{
	"app":           true,
	"update.tar.gz": true,
	"update.delta":  true,
}

// CleanLeftovers removes stale work directories (".<app dir>.update-<digits>")
// left behind next to the app directory when Windows AV scanning or an interrupted
// install prevented immediate removal. Skipped on macOS where a helper cleans them.
func CleanLeftovers() {
	if runtime.GOOS == "darwin" || !mygo.Updater.Enabled() {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	cleanLeftovers(filepath.Dir(exe), time.Now())
}

func cleanLeftovers(appDir string, now time.Time) {
	parent := filepath.Dir(appDir)
	prefix := "." + filepath.Base(appDir) + ".update-"
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || !strings.HasPrefix(name, prefix) || !isDigits(name[len(prefix):]) {
			continue
		}
		dir := filepath.Join(parent, name)
		if isLeftover(dir, now) {
			_ = os.RemoveAll(dir)
		}
	}
}

func isLeftover(dir string, now time.Time) bool {
	top, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range top {
		if !leftoverEntries[e.Name()] || e.IsDir() != (e.Name() == "app") || e.Type()&fs.ModeSymlink != 0 {
			return false
		}
	}
	old := true
	err = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if now.Sub(info.ModTime()) < leftoverAge {
			old = false
			return filepath.SkipAll
		}
		return nil
	})
	return err == nil && old
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
