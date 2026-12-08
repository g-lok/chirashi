package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func delugeTestExtraction(numSlices, rate, channels int) *SliceExtraction {
	const framesPerSlice = 2205
	pcm := make([]float32, numSlices*framesPerSlice*channels)
	cues := make([]WavCueMarker, numSlices)
	for s := 0; s < numSlices; s++ {
		cues[s] = WavCueMarker{SliceID: s, Position: uint32(s * framesPerSlice)}
		level := float32(s+1) / float32(numSlices+1)
		for f := 0; f < framesPerSlice; f++ {
			for c := 0; c < channels; c++ {
				pcm[(s*framesPerSlice+f)*channels+c] = level
			}
		}
	}
	return &SliceExtraction{
		Metadata:    RexMetadata{SampleRate: rate, Channels: channels, BitDepth: 16},
		CuePoints:   cues,
		Interleaved: pcm,
		TotalFrames: numSlices * framesPerSlice,
	}
}

func TestEncodeDelugeKit_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	ext := delugeTestExtraction(3, delugeSampleRate, 1)
	if err := EncodeDelugeKit(dir, ext, "My Kit"); err != nil {
		t.Fatalf("EncodeDelugeKit: %v", err)
	}

	kitPath := filepath.Join(dir, "KITS", "My_Kit.XML")
	kitData, err := os.ReadFile(kitPath)
	if err != nil {
		t.Fatalf("read kit: %v", err)
	}
	kit := string(kitData)
	for _, want := range []string{
		"<kit ",
		"<soundSources>",
		`fileName="SAMPLES/My_Kit/slice01.wav"`,
		`fileName="SAMPLES/My_Kit/slice03.wav"`,
		`endSamplePos="2205"`,
		"<selectedDrumIndex>0</selectedDrumIndex>",
	} {
		if !strings.Contains(kit, want) {
			t.Errorf("kit XML missing %q", want)
		}
	}

	for i := 1; i <= 3; i++ {
		wavPath := filepath.Join(dir, "SAMPLES", "My_Kit", "slice0"+string(rune('0'+i))+".wav")
		if _, err := os.Stat(wavPath); err != nil {
			t.Errorf("missing sample %s: %v", wavPath, err)
		}
	}

	slices, err := (&DelugeReader{}).ReadPath(kitPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 3 {
		t.Fatalf("expected 3 slices, got %d", len(slices))
	}
	for i, slice := range slices {
		if slice.Metadata.SampleRate != delugeSampleRate {
			t.Errorf("slice %d rate = %d, want %d", i, slice.Metadata.SampleRate, delugeSampleRate)
		}
		if slice.Metadata.BitDepth != delugeBitDepth {
			t.Errorf("slice %d bit depth = %d, want %d", i, slice.Metadata.BitDepth, delugeBitDepth)
		}
		if slice.TotalFrames != 2205 {
			t.Errorf("slice %d frames = %d, want 2205", i, slice.TotalFrames)
		}
	}
}

func TestEncodeDelugeKit_Limit(t *testing.T) {
	dir := t.TempDir()
	ext := delugeTestExtraction(delugeMaxPads+1, delugeSampleRate, 1)
	err := EncodeDelugeKit(dir, ext, "Too Many")
	if err == nil {
		t.Fatal("expected Deluge pad limit error")
	}
	if !strings.Contains(err.Error(), "exceeds Deluge limit") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDelugeReader_AlternateSampleLayout(t *testing.T) {
	dir := t.TempDir()
	kitDir := filepath.Join(dir, "KITS", "Kit")
	if err := os.MkdirAll(kitDir, 0o755); err != nil {
		t.Fatal(err)
	}

	ext := delugeTestExtraction(1, delugeSampleRate, 1)
	wavPath := filepath.Join(kitDir, "slice01.wav")
	f, err := os.Create(wavPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := EncodeWavContainer(f, ext, delugeBitDepth); err != nil {
		f.Close()
		t.Fatalf("encode wav: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	kit := `<?xml version="1.0" encoding="UTF-8"?>
<kit firmwareVersion="c1.3.0" earliestCompatibleFirmware="4.1.0-alpha">
	<defaultParams/>
	<soundSources>
		<sound name="Kick" mode="subtractive">
			<osc1 type="sample" loopMode="1" fileName="SAMPLES/Kit/slice01.wav">
				<zone startSamplePos="0" endSamplePos="2205"/>
			</osc1>
			<defaultParams/>
		</sound>
	</soundSources>
</kit>`
	kitPath := filepath.Join(dir, "KITS", "Kit.XML")
	if err := os.WriteFile(kitPath, []byte(kit), 0o644); err != nil {
		t.Fatal(err)
	}

	slices, err := (&DelugeReader{}).ReadPath(kitPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
	if slices[0].CuePoints[0].Label != "Kick" {
		t.Errorf("label = %q, want Kick", slices[0].CuePoints[0].Label)
	}
}

func TestForceDelugeSpec(t *testing.T) {
	ext := delugeTestExtraction(2, 48000, 2)
	ext.Metadata.BitDepth = 24
	if err := ForceDelugeSpec(ext); err != nil {
		t.Fatalf("ForceDelugeSpec: %v", err)
	}
	if ext.Metadata.SampleRate != delugeSampleRate {
		t.Errorf("rate = %d, want %d", ext.Metadata.SampleRate, delugeSampleRate)
	}
	if ext.Metadata.BitDepth != delugeBitDepth {
		t.Errorf("bit depth = %d, want %d", ext.Metadata.BitDepth, delugeBitDepth)
	}
	if ext.Metadata.Channels != 2 {
		t.Errorf("channels = %d, want 2 (Deluge supports stereo)", ext.Metadata.Channels)
	}
}
