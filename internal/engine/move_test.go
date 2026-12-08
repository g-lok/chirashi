package engine

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func moveTestExtraction(numSlices, rate, channels int) *SliceExtraction {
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

func TestEncodeMoveBundle_RoundTrip(t *testing.T) {
	ext := moveTestExtraction(4, moveSampleRate, 1)
	var buf bytes.Buffer
	if err := EncodeMoveBundle(&buf, ext, "My Kit"); err != nil {
		t.Fatalf("EncodeMoveBundle: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("open bundle: %v", err)
	}

	var presetData []byte
	entries := map[string]bool{}
	for _, f := range zr.File {
		entries[f.Name] = true
		if f.Name == "Preset.ablpreset" {
			presetData, err = readZipFile(f)
			if err != nil {
				t.Fatalf("read preset: %v", err)
			}
		}
	}
	for _, name := range []string{
		"Preset.ablpreset", "BundleInfo.json",
		"Samples/slice01.wav", "Samples/slice02.wav",
		"Samples/slice03.wav", "Samples/slice04.wav",
	} {
		if !entries[name] {
			t.Errorf("bundle missing %s", name)
		}
	}

	var preset movePresetDoc
	if err := json.Unmarshal(presetData, &preset); err != nil {
		t.Fatalf("parse preset: %v", err)
	}
	if preset.Kind != "instrumentRack" {
		t.Errorf("kind = %q, want instrumentRack", preset.Kind)
	}
	if preset.Name != "My Kit" {
		t.Errorf("name = %q, want My Kit", preset.Name)
	}
	if preset.LockID != moveLockID || preset.LockSeal != moveRackLockSeal {
		t.Errorf("top lock = (%d,%d), want (%d,%d)", preset.LockID, preset.LockSeal, moveLockID, moveRackLockSeal)
	}
	if len(preset.Chains) != 1 || len(preset.Chains[0].Devices) != 1 {
		t.Fatalf("unexpected rack shape")
	}
	drumRack := preset.Chains[0].Devices[0]
	if drumRack.Kind != "drumRack" {
		t.Fatalf("inner kind = %q, want drumRack", drumRack.Kind)
	}
	if len(drumRack.Chains) != 4 {
		t.Fatalf("pads = %d, want 4", len(drumRack.Chains))
	}
	for i, pad := range drumRack.Chains {
		if pad.DrumZone == nil {
			t.Fatalf("pad %d missing drumZoneSettings", i)
		}
		if pad.DrumZone.ReceivingNote != moveFirstNote+i {
			t.Errorf("pad %d note = %d, want %d", i, pad.DrumZone.ReceivingNote, moveFirstNote+i)
		}
		if len(pad.Devices) != 1 || pad.Devices[0].Kind != "drumCell" {
			t.Fatalf("pad %d is not a drumCell", i)
		}
		uri, _ := pad.Devices[0].DeviceData["sampleUri"].(string)
		want := "Samples/slice0" + string(rune('1'+i)) + ".wav"
		if uri != want {
			t.Errorf("pad %d sampleUri = %q, want %q", i, uri, want)
		}
		params := pad.Devices[0].Parameters
		if len(params) != 43 {
			t.Errorf("pad %d has %d parameters, want 43", i, len(params))
		}
		hold, _ := params["Voice_Envelope_Hold"].(float64)
		if math.Abs(hold-0.15) > 0.001 { // 2205/44100 + 0.1
			t.Errorf("pad %d hold = %v, want 0.15", i, hold)
		}
	}

	slices, err := (&MoveReader{}).Read(buf.Bytes(), 0)
	if err != nil {
		t.Fatalf("MoveReader.Read: %v", err)
	}
	if len(slices) != 4 {
		t.Fatalf("decoded %d slices, want 4", len(slices))
	}
	for i, slice := range slices {
		if slice.TotalFrames != 2205 {
			t.Errorf("slice %d frames = %d, want 2205", i, slice.TotalFrames)
		}
		if slice.Metadata.SampleRate != moveSampleRate {
			t.Errorf("slice %d rate = %d, want %d", i, slice.Metadata.SampleRate, moveSampleRate)
		}
		wantLevel := float32(i+1) / 5.0
		got := slice.Interleaved[0]
		if math.Abs(float64(got-wantLevel)) > 1.0/32767.0 {
			t.Errorf("slice %d level = %v, want %v", i, got, wantLevel)
		}
	}
}

func TestEncodeMoveBundle_TooManySlices(t *testing.T) {
	ext := moveTestExtraction(moveMaxPads+1, moveSampleRate, 1)
	var buf bytes.Buffer
	err := EncodeMoveBundle(&buf, ext, "Too Big")
	if err == nil {
		t.Fatal("expected error for oversized bundle")
	}
	if !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestForceMoveSpec(t *testing.T) {
	ext := moveTestExtraction(2, 48000, 2)
	ext.Metadata.BitDepth = 24
	if err := ForceMoveSpec(ext); err != nil {
		t.Fatalf("ForceMoveSpec: %v", err)
	}
	if ext.Metadata.SampleRate != moveSampleRate {
		t.Errorf("rate = %d, want %d", ext.Metadata.SampleRate, moveSampleRate)
	}
	if ext.Metadata.BitDepth != moveBitDepth {
		t.Errorf("bit depth = %d, want %d", ext.Metadata.BitDepth, moveBitDepth)
	}
	if ext.Metadata.Channels != 2 {
		t.Errorf("channels = %d, want 2", ext.Metadata.Channels)
	}
	if ext.TotalFrames == 0 {
		t.Error("expected resampled frames")
	}
}

func TestMovePreset_HasPads(t *testing.T) {
	preset := buildMovePreset("Kit", []SliceExtraction{
		{Metadata: RexMetadata{SampleRate: moveSampleRate, Channels: 1}, TotalFrames: 100},
	}, []string{"Samples/slice01.wav"})
	if !movePresetHasPads(&preset) {
		t.Fatal("expected preset to contain pads")
	}
	if len(collectMovePads(preset.Chains)) != 1 {
		t.Fatalf("expected one pad")
	}
}
