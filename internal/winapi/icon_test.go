package winapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIcon(t *testing.T) {
	path := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
	img, err := Icon(path, 64)
	if err != nil {
		t.Fatal(err)
	}
	full, empty := 0, 0
	for i := 3; i < len(img.Pix); i += 4 {
		switch img.Pix[i] {
		case 0xff:
			full++
		case 0:
			empty++
		}
	}
	if full < 64 || empty < 64 {
		t.Errorf("%d opaque and %d transparent pixels: no icon", full, empty)
	}
	if _, err := Icon(filepath.Join(t.TempDir(), "none.exe"), 64); err == nil {
		t.Error("a missing file has no icon")
	}
	running, err := RunningExes()
	if self, _ := os.Executable(); err != nil || running[strings.ToLower(filepath.Base(self))] == "" {
		t.Errorf("this test does not run? %v", err)
	}
}
