package chirashi_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/g-lok/chirashi/internal/engine"
)

func readBlackboxPatches(t *testing.T, dir string) []string {
	t.Helper()
	root := filepath.Join(dir, "UserPatches", "Slicer")
	var patches []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && info.Name() == "patch.xml" {
			patches = append(patches, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return patches
}

func TestFormat_FLAG_BLACKBOX_ReadBack(t *testing.T) {
	if !hasBinary() {
		t.Skip("binary not found; build with `mise run build` first")
	}

	dir := t.TempDir()
	in := filepath.Join(dir, "loop.wav")
	writeCueWAV(t, in, 3, 64)
	out := filepath.Join(dir, "out")
	if output, err := runChirashi(t, "-f", "blackbox", "-e", out, in); err != nil {
		t.Fatalf("convert failed: %v\n%s", err, output)
	}

	patches := readBlackboxPatches(t, out)
	if len(patches) != 1 {
		t.Fatalf("got %d patches, want 1", len(patches))
	}
	patchDir := filepath.Dir(patches[0])
	entries, err := os.ReadDir(patchDir)
	if err != nil {
		t.Fatal(err)
	}
	names := make(map[string]bool)
	for _, e := range entries {
		names[e.Name()] = true
	}
	if !names["patch.xml"] {
		t.Error("patch folder has no patch.xml")
	}
	if !names["loop.wav"] {
		t.Errorf("patch folder has no loop.wav, entries: %v", names)
	}

	xmlData, err := os.ReadFile(patches[0])
	if err != nil {
		t.Fatal(err)
	}
	xmlText := string(xmlData)
	for _, want := range []string{
		`<track type="slicertrack">`,
		`<cell type="slicer">`,
		`filename="loop.wav"`,
		`<slice pos="0"/>`,
	} {
		if !strings.Contains(xmlText, want) {
			t.Errorf("patch.xml missing %q", want)
		}
	}
	if got := strings.Count(xmlText, "<slice pos="); got != 3 {
		t.Errorf("patch.xml has %d slices, want 3", got)
	}

	// Sample rate/bit depth are forced by the device spec.
	ext, err := (&engine.BlackboxReader{}).ReadPath(patches[0], 0)
	if err != nil {
		t.Fatalf("read back patch: %v", err)
	}
	if len(ext) != 3 {
		t.Fatalf("read back %d slices, want 3", len(ext))
	}
	for _, slice := range ext {
		if slice.Metadata.SampleRate != 48000 || slice.Metadata.BitDepth != 24 {
			t.Errorf("slice = %d Hz / %d bit, want 48000/24",
				slice.Metadata.SampleRate, slice.Metadata.BitDepth)
		}
	}
}

func TestFormat_FLAG_BLACKBOX_OutputFile(t *testing.T) {
	if !hasBinary() {
		t.Skip("binary not found; build with `mise run build` first")
	}

	dir := t.TempDir()
	in := filepath.Join(dir, "loop.wav")
	writeCueWAV(t, in, 2, 64)
	out := filepath.Join(dir, "out")
	target := filepath.Join(out, "MyChop")
	if output, err := runChirashi(t, "-f", "blackbox", "-o", target, in); err != nil {
		t.Fatalf("convert failed: %v\n%s", err, output)
	}

	patch := filepath.Join(out, "UserPatches", "Slicer", "MyChop", "patch.xml")
	if _, err := os.Stat(patch); err != nil {
		t.Fatalf("expected %s: %v", patch, err)
	}
	if _, err := os.Stat(filepath.Join(out, "UserPatches", "Slicer", "MyChop", "MyChop.wav")); err != nil {
		t.Fatalf("expected companion WAV: %v", err)
	}
}

func TestFormat_FLAG_BLACKBOX_SplitsWithoutLoss(t *testing.T) {
	if !hasBinary() {
		t.Skip("binary not found; build with `mise run build` first")
	}

	dir := t.TempDir()
	in := filepath.Join(dir, "loop.wav")
	writeCueWAV(t, in, 129, 16)
	out := filepath.Join(dir, "out")
	if output, err := runChirashi(t, "-f", "blackbox", "-e", out, in); err != nil {
		t.Fatalf("convert failed: %v\n%s", err, output)
	}

	patches := readBlackboxPatches(t, out)
	if len(patches) != 2 {
		t.Fatalf("got %d patches, want 2", len(patches))
	}

	totalSlices := 0
	for _, patch := range patches {
		slices, err := (&engine.BlackboxReader{}).ReadPath(patch, 0)
		if err != nil {
			t.Fatalf("read %s: %v", patch, err)
		}
		if len(slices) > 128 {
			t.Errorf("patch %s has %d slices, limit 128", patch, len(slices))
		}
		totalSlices += len(slices)
	}
	if totalSlices != 129 {
		t.Errorf("total slices = %d, want 129 (no loss)", totalSlices)
	}
}
