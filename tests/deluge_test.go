package chirashi_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/g-lok/chirashi/internal/engine"
)

func readDelugeKits(t *testing.T, dir string) []string {
	t.Helper()
	kitsDir := filepath.Join(dir, "KITS")
	entries, err := os.ReadDir(kitsDir)
	if err != nil {
		t.Fatal(err)
	}
	var kits []string
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".xml") {
			kits = append(kits, filepath.Join(kitsDir, e.Name()))
		}
	}
	return kits
}

func TestFormat_FLAG_DELUGE_ReadBack(t *testing.T) {
	if !hasBinary() {
		t.Skip("binary not found; build with `mise run build` first")
	}

	dir := t.TempDir()
	in := filepath.Join(dir, "loop.wav")
	writeCueWAV(t, in, 3, 64)
	out := filepath.Join(dir, "out")
	if output, err := runChirashi(t, "-f", "deluge", "-e", out, in); err != nil {
		t.Fatalf("convert failed: %v\n%s", err, output)
	}

	kits := readDelugeKits(t, out)
	if len(kits) != 1 {
		t.Fatalf("got %d kits, want 1", len(kits))
	}
	samplesDir := filepath.Join(out, "SAMPLES", "loop")
	samples, err := os.ReadDir(samplesDir)
	if err != nil {
		t.Fatalf("read samples: %v", err)
	}
	if len(samples) != 3 {
		t.Fatalf("got %d sample WAVs, want 3", len(samples))
	}

	roundTrip := filepath.Join(dir, "roundtrip.wav")
	if output, err := runChirashi(t, "-f", "wav", "-o", roundTrip, kits[0]); err != nil {
		t.Fatalf("read-back failed: %v\n%s", err, output)
	}
	raw, err := os.ReadFile(roundTrip)
	if err != nil {
		t.Fatal(err)
	}
	slices, err := (&engine.WAVReader{}).Read(raw, 0)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if len(slices) != 3 {
		t.Fatalf("round-trip output has %d slices, want 3", len(slices))
	}
	for _, slice := range slices {
		if slice.Metadata.SampleRate != 44100 || slice.Metadata.Channels != 1 {
			t.Errorf("round-trip = %d Hz / %d ch, want 44100/1",
				slice.Metadata.SampleRate, slice.Metadata.Channels)
		}
	}
}

func TestFormat_FLAG_DELUGE_OutputFile(t *testing.T) {
	if !hasBinary() {
		t.Skip("binary not found; build with `mise run build` first")
	}

	dir := t.TempDir()
	in := filepath.Join(dir, "loop.wav")
	writeCueWAV(t, in, 2, 64)
	out := filepath.Join(dir, "out")
	target := filepath.Join(out, "kit.XML")
	if output, err := runChirashi(t, "-f", "deluge", "-o", target, in); err != nil {
		t.Fatalf("convert failed: %v\n%s", err, output)
	}

	kitPath := filepath.Join(out, "KITS", "kit.XML")
	if _, err := os.Stat(kitPath); err != nil {
		t.Fatalf("expected %s: %v", kitPath, err)
	}
	if _, err := os.Stat(filepath.Join(out, "SAMPLES", "kit", "slice01.wav")); err != nil {
		t.Fatalf("expected sample next to kit: %v", err)
	}
}

func TestFormat_FLAG_DELUGE_SplitsWithoutLoss(t *testing.T) {
	if !hasBinary() {
		t.Skip("binary not found; build with `mise run build` first")
	}

	dir := t.TempDir()
	in := filepath.Join(dir, "loop.wav")
	writeCueWAV(t, in, 129, 16)
	out := filepath.Join(dir, "out")
	if output, err := runChirashi(t, "-f", "deluge", "-e", out, in); err != nil {
		t.Fatalf("convert failed: %v\n%s", err, output)
	}

	kits := readDelugeKits(t, out)
	if len(kits) != 2 {
		t.Fatalf("got %d kits, want 2", len(kits))
	}
	totalSamples := 0
	for _, kit := range kits {
		kitName := strings.TrimSuffix(filepath.Base(kit), filepath.Ext(kit))
		samples, err := os.ReadDir(filepath.Join(out, "SAMPLES", kitName))
		if err != nil {
			t.Fatalf("read samples for %s: %v", kitName, err)
		}
		if len(samples) > 128 {
			t.Errorf("kit %s has %d samples, limit 128", kitName, len(samples))
		}
		totalSamples += len(samples)
	}
	if totalSamples != 129 {
		t.Errorf("total samples = %d, want 129 (no loss)", totalSamples)
	}
}
