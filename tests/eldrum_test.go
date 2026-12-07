package chirashi_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/g-lok/chirashi/internal/engine"
)

func writeCueWAV(t *testing.T, path string, slices, framesPerSlice int) {
	t.Helper()
	const sampleRate = 44100

	samples := make([]int16, slices*framesPerSlice)
	for i := range samples {
		samples[i] = int16(100 + i%1000)
	}
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	binary.Write(&buf, binary.LittleEndian, uint32(0)) // patched later
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	binary.Write(&buf, binary.LittleEndian, uint32(16))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, uint32(sampleRate))
	binary.Write(&buf, binary.LittleEndian, uint32(sampleRate*2))
	binary.Write(&buf, binary.LittleEndian, uint16(2))
	binary.Write(&buf, binary.LittleEndian, uint16(16))

	buf.WriteString("data")
	binary.Write(&buf, binary.LittleEndian, uint32(len(samples)*2))
	for _, s := range samples {
		binary.Write(&buf, binary.LittleEndian, s)
	}

	buf.WriteString("cue ")
	binary.Write(&buf, binary.LittleEndian, uint32(4+slices*24))
	binary.Write(&buf, binary.LittleEndian, uint32(slices))
	for i := 0; i < slices; i++ {
		binary.Write(&buf, binary.LittleEndian, uint32(i+1))
		binary.Write(&buf, binary.LittleEndian, uint32(i*framesPerSlice))
		buf.WriteString("data")
		binary.Write(&buf, binary.LittleEndian, uint32(0))
		binary.Write(&buf, binary.LittleEndian, uint32(0))
		binary.Write(&buf, binary.LittleEndian, uint32(i*framesPerSlice))
	}

	data := buf.Bytes()
	binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readELDrumKits(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var mappings []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		kitDir := filepath.Join(dir, e.Name())
		files, err := os.ReadDir(kitDir)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, f := range files {
			if strings.HasSuffix(f.Name(), ".eldrum") {
				found = true
				mappings = append(mappings, filepath.Join(kitDir, f.Name()))
			}
		}
		if !found {
			t.Errorf("kit folder %s has no .eldrum mapping", kitDir)
		}
	}
	return mappings
}

func TestFormat_FLAG_ELDRUM_SplitsWithoutLoss(t *testing.T) {
	if !hasBinary() {
		t.Skip("binary not found; build with `mise run build` first")
	}

	cases := []struct {
		name     string
		args     []string
		wantKits int
		maxZones int
	}{
		{name: "default 9 slices", wantKits: 2, maxZones: 8},
		{name: "user -l 16 clamps to 8", args: []string{"-l", "16"}, wantKits: 2, maxZones: 8},
		{name: "normalize 9 into groups of 3", args: []string{"-l", "4", "--normalize-splits"}, wantKits: 3, maxZones: 4},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			in := filepath.Join(dir, "loop.wav")
			writeCueWAV(t, in, 9, 64)
			out := filepath.Join(dir, "out")
			args := append([]string{"-f", "eldrum", "-e", out}, tc.args...)
			args = append(args, in)
			output, err := runChirashi(t, args...)
			if err != nil {
				t.Fatalf("convert failed: %v\n%s", err, output)
			}

			mappings := readELDrumKits(t, out)
			if len(mappings) != tc.wantKits {
				t.Fatalf("got %d kits, want %d: %v", len(mappings), tc.wantKits, mappings)
			}
			totalZones := 0
			for _, mapping := range mappings {
				data, err := os.ReadFile(mapping)
				if err != nil {
					t.Fatal(err)
				}
				zones := strings.Count(string(data), "[[key-zones]]")
				if zones == 0 || zones > tc.maxZones {
					t.Errorf("%s has %d zones, want 1..%d", mapping, zones, tc.maxZones)
				}
				totalZones += zones

				kitDir := filepath.Dir(mapping)
				wavs, _ := filepath.Glob(filepath.Join(kitDir, "*.wav"))
				if len(wavs) != zones {
					t.Errorf("%s has %d WAVs but %d zones", kitDir, len(wavs), zones)
				}
				for _, wav := range wavs {
					raw, err := os.ReadFile(wav)
					if err != nil {
						t.Fatal(err)
					}
					slices, err := (&engine.WAVReader{}).Read(raw, 0)
					if err != nil {
						t.Fatalf("%s: %v", wav, err)
					}
					if len(slices) != 1 {
						t.Errorf("%s decoded as %d slices, want 1", wav, len(slices))
					}
					meta := slices[0].Metadata
					if meta.SampleRate != 48000 || meta.Channels != 1 || meta.BitDepth != 24 {
						t.Errorf("%s = %d Hz / %d ch / %d-bit, want 48000/1/24", wav, meta.SampleRate, meta.Channels, meta.BitDepth)
					}
				}
			}
			if totalZones != 9 {
				t.Errorf("total zones = %d, want 9 (no truncation)", totalZones)
			}
		})
	}
}

func TestFormat_FLAG_ELDRUM_RespectsLibraryOutput(t *testing.T) {
	if !hasBinary() {
		t.Skip("binary not found; build with `mise run build` first")
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "MyLongKitNameThatMustBeTrimmed.wav")
	writeCueWAV(t, in, 2, 64)
	out := filepath.Join(dir, "out")
	if output, err := runChirashi(t, "-f", "eldrum", "-e", out, in); err != nil {
		t.Fatalf("convert failed: %v\n%s", err, output)
	}
	mappings := readELDrumKits(t, out)
	if len(mappings) != 1 {
		t.Fatalf("got %d kits, want 1", len(mappings))
	}
	base := filepath.Base(filepath.Dir(mappings[0]))
	if len([]rune(base)) > 16 {
		t.Errorf("kit name %q exceeds 16 characters", base)
	}
	if !strings.HasSuffix(mappings[0], base+".eldrum") {
		t.Errorf("mapping %q does not match kit name %q", mappings[0], base)
	}
}

func TestFormat_FLAG_ELDRUM_OutputFileSplits(t *testing.T) {
	if !hasBinary() {
		t.Skip("binary not found; build with `mise run build` first")
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "loop.wav")
	writeCueWAV(t, in, 9, 64)
	out := filepath.Join(dir, "kits")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(out, "kit.eldrum")
	if output, err := runChirashi(t, "-f", "eldrum", "-o", target, in); err != nil {
		t.Fatalf("convert failed: %v\n%s", err, output)
	}

	// Both chunks must produce distinct kit folders. Writing both to the same
	// folder silently loses the second half of the input.
	mappings := readELDrumKits(t, out)
	if len(mappings) != 2 {
		t.Fatalf("got %d kits, want 2: %v", len(mappings), mappings)
	}
	totalZones := 0
	for _, mapping := range mappings {
		data, err := os.ReadFile(mapping)
		if err != nil {
			t.Fatal(err)
		}
		totalZones += strings.Count(string(data), "[[key-zones]]")
	}
	if totalZones != 9 {
		t.Errorf("total zones = %d, want 9 (no loss)", totalZones)
	}
}

func TestFormat_FLAG_ELDRUM_ReadBack(t *testing.T) {
	if !hasBinary() {
		t.Skip("binary not found; build with `mise run build` first")
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "loop.wav")
	writeCueWAV(t, in, 3, 64)
	out := filepath.Join(dir, "out")
	if output, err := runChirashi(t, "-f", "eldrum", "-e", out, in); err != nil {
		t.Fatalf("convert failed: %v\n%s", err, output)
	}
	mappings := readELDrumKits(t, out)
	if len(mappings) != 1 {
		t.Fatalf("got %d kits, want 1", len(mappings))
	}

	roundTrip := filepath.Join(dir, "roundtrip.wav")
	if output, err := runChirashi(t, "-f", "wav", "-o", roundTrip, mappings[0]); err != nil {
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
		meta := slice.Metadata
		if meta.SampleRate != 48000 || meta.Channels != 1 {
			t.Errorf("round-trip = %d Hz / %d ch, want 48000/1", meta.SampleRate, meta.Channels)
		}
	}
}
