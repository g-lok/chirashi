package engine

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func eldrumTestExtraction(numSlices int) *SliceExtraction {
	const framesPerSlice = 480
	pcm := make([]float32, numSlices*framesPerSlice)
	cues := make([]WavCueMarker, numSlices)
	for s := 0; s < numSlices; s++ {
		cues[s] = WavCueMarker{
			SliceID:  s,
			Position: uint32(s * framesPerSlice),
			Label:    "Slice",
		}
		level := float32(s+1) / 16.0
		for i := 0; i < framesPerSlice; i++ {
			pcm[s*framesPerSlice+i] = level
		}
	}
	return &SliceExtraction{
		Metadata: RexMetadata{
			SampleRate: 48000,
			Channels:   1,
			BitDepth:   24,
		},
		CuePoints:   cues,
		Interleaved: pcm,
		TotalFrames: numSlices * framesPerSlice,
	}
}

func TestEncodeELDrum_RoundTrip(t *testing.T) {
	parent := t.TempDir()
	ext := eldrumTestExtraction(8)

	if err := EncodeELDrum(parent, ext, "My Kit"); err != nil {
		t.Fatalf("EncodeELDrum: %v", err)
	}

	kitDir := filepath.Join(parent, "My Kit")
	mappingPath := filepath.Join(kitDir, "My Kit.eldrum")
	mapping, err := os.ReadFile(mappingPath)
	if err != nil {
		t.Fatalf("read mapping: %v", err)
	}
	text := string(mapping)
	if strings.Count(text, "[[key-zones]]") != 8 {
		t.Fatalf("expected 8 key zones, got:\n%s", text)
	}
	for _, pitch := range eldrumPitches {
		if !strings.Contains(text, fmt.Sprintf("pitch = %d", pitch)) {
			t.Errorf("mapping missing pitch %d", pitch)
		}
	}
	for i := 1; i <= 8; i++ {
		name := fmt.Sprintf("%02d.wav", i)
		if _, err := os.Stat(filepath.Join(kitDir, name)); err != nil {
			t.Errorf("missing WAV %s: %v", name, err)
		}
	}

	slices, err := (&ELDrumReader{}).ReadPath(mappingPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 8 {
		t.Fatalf("expected 8 slices, got %d", len(slices))
	}
	for i, slice := range slices {
		if slice.Metadata.SampleRate != 48000 {
			t.Errorf("slice %d rate = %d, want 48000", i, slice.Metadata.SampleRate)
		}
		if slice.Metadata.Channels != 1 {
			t.Errorf("slice %d channels = %d, want mono", i, slice.Metadata.Channels)
		}
		if slice.Metadata.BitDepth != 24 {
			t.Errorf("slice %d bit depth = %d, want 24", i, slice.Metadata.BitDepth)
		}
		if slice.TotalFrames != 480 {
			t.Errorf("slice %d frames = %d, want 480", i, slice.TotalFrames)
		}
		want := float32(i+1) / 16.0
		if math.Abs(float64(slice.Interleaved[0]-want)) > 1e-5 {
			t.Errorf("slice %d first sample = %f, want %f", i, slice.Interleaved[0], want)
		}
	}
}

func TestEncodeELDrum_KitNameLimit(t *testing.T) {
	parent := t.TempDir()
	name := "This Kit Name Is Much Too Long"
	if err := EncodeELDrum(parent, eldrumTestExtraction(1), name); err != nil {
		t.Fatalf("EncodeELDrum: %v", err)
	}
	want := sanitizeELDrumKitName(name)
	if len([]rune(want)) > 16 {
		t.Fatalf("sanitized name %q exceeds 16 characters", want)
	}
	if _, err := os.Stat(filepath.Join(parent, want, want+".eldrum")); err != nil {
		t.Fatalf("expected kit folder %q: %v", want, err)
	}
}

func TestEncodeELDrum_RejectsTooManySlices(t *testing.T) {
	if err := EncodeELDrum(t.TempDir(), eldrumTestExtraction(9), "Too Many"); err == nil {
		t.Fatal("expected error for 9 slices")
	}
}

func TestELDrumReader_MissingSample(t *testing.T) {
	dir := t.TempDir()
	mapping := filepath.Join(dir, "kit.eldrum")
	data := "# ELEKTRON DRUM SET MAPPING FORMAT\nversion = 0\nname = \"kit\"\n\n" +
		"[[key-zones]]\npitch = 60\nkey-center = 60.0\n\n" +
		"[[key-zones.velocity-layers]]\nvelocity = 0.25\nstrategy = 'Forward'\n\n" +
		"[[key-zones.velocity-layers.sample-slots]]\nsample = \"missing.wav\"\n"
	if err := os.WriteFile(mapping, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (&ELDrumReader{}).ReadPath(mapping, 0); err == nil {
		t.Fatal("expected missing sample error")
	}
}

func TestELDrumReader_MalformedMapping(t *testing.T) {
	dir := t.TempDir()
	mapping := filepath.Join(dir, "kit.eldrum")
	if err := os.WriteFile(mapping, []byte("not a mapping\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (&ELDrumReader{}).ReadPath(mapping, 0); err == nil {
		t.Fatal("expected malformed mapping error")
	}
}

func TestForceELDrumSpec(t *testing.T) {
	ext := testExtraction() // 44.1 kHz stereo
	if err := ForceELDrumSpec(ext); err != nil {
		t.Fatalf("ForceELDrumSpec: %v", err)
	}
	if ext.Metadata.Channels != 1 {
		t.Errorf("channels = %d, want 1", ext.Metadata.Channels)
	}
	if ext.Metadata.SampleRate != 48000 {
		t.Errorf("rate = %d, want 48000", ext.Metadata.SampleRate)
	}
	if ext.Metadata.BitDepth != 24 {
		t.Errorf("bit depth = %d, want 24", ext.Metadata.BitDepth)
	}
}
