package chirashi_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormat_XPM_ReadBack(t *testing.T) {
	if !hasBinary() {
		t.Skip("binary not found")
	}
	rexFile := findTestREX()
	if rexFile == "" {
		t.Skip("no test REX file found")
	}

	dir := t.TempDir()
	output, err := runChirashi(t,
		"--format", "xpm",
		"--output-dir", dir,
		rexFile,
	)
	if err != nil {
		t.Fatalf("convert to xpm failed: %v\n%s", err, output)
	}

	var xpmPath string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".xpm") {
			xpmPath = filepath.Join(dir, e.Name())
		}
	}
	if xpmPath == "" {
		t.Fatal("no .xpm output file found")
	}

	info, err := runChirashi(t, "--info", xpmPath)
	if err != nil {
		t.Fatalf("xpm reader failed: %v\n%s", err, info)
	}
	if !strings.Contains(info, "Akai MPC Program") {
		t.Fatalf("--info did not detect an MPC program:\n%s", info)
	}

	// Read back and re-emit audio; the reader must reconstruct the slices from
	// the companion WAV and pad trim points.
	outDir := t.TempDir()
	output, err = runChirashi(t,
		"--format", "wav",
		"--output-dir", outDir,
		xpmPath,
	)
	if err != nil {
		t.Fatalf("xpm -> wav failed: %v\n%s", err, output)
	}
	entries, _ = os.ReadDir(outDir)
	wavFound := false
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".wav") {
			wavFound = true
		}
	}
	if !wavFound {
		t.Fatal("no .wav output produced from .xpm")
	}
}
