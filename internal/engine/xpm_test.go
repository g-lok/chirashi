package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeXPMTestWAV(t *testing.T, path string, ext *SliceExtraction) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	extCopy := *ext
	extCopy.CuePoints = nil
	if err := EncodeWavContainer(f, &extCopy, 16); err != nil {
		t.Fatalf("EncodeWavContainer: %v", err)
	}
}

func TestXPMReader_ReadEncodeRoundTrip(t *testing.T) {
	dir := t.TempDir()
	ext := testExtraction()

	wavPath := filepath.Join(dir, "kit.wav")
	writeXPMTestWAV(t, wavPath, ext)

	xpmPath := filepath.Join(dir, "kit.xpm")
	f, err := os.Create(xpmPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := EncodeXPM(f, ext, "kit.wav", "kit"); err != nil {
		f.Close()
		t.Fatalf("EncodeXPM: %v", err)
	}
	f.Close()

	slices, err := (&XPMReader{}).ReadPath(xpmPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(slices))
	}
	if slices[0].TotalFrames != 22050 || slices[1].TotalFrames != 22050 {
		t.Fatalf("unexpected trim lengths: %d, %d", slices[0].TotalFrames, slices[1].TotalFrames)
	}
	if len(slices[0].CuePoints) != 1 || slices[0].CuePoints[0].Position != 0 {
		t.Fatal("expected a single cue at frame 0 per pad")
	}
	// The original halves were constant 0.5; trimming must not shift them.
	if slices[0].Interleaved[0] != 0.5 || slices[1].Interleaved[0] != 0.5 {
		t.Fatal("slice content changed during trim")
	}
}

func TestXPMReader_KeygroupUppercaseSample(t *testing.T) {
	dir := t.TempDir()
	ext := delugeTestExtraction(1, 44100, 1)
	wavPath := filepath.Join(dir, "Piano_C3.WAV")
	writeXPMTestWAV(t, wavPath, ext)

	// Keygroup programs store SampleName without an extension and may leave
	// SampleEnd at 0 ("play the whole file").
	data := `<?xml version="1.0" encoding="UTF-8"?>
<MPCVObject>
  <Version><File_Version>2.1</File_Version></Version>
  <Program type="Keygroup">
    <ProgramName>Piano</ProgramName>
    <Instruments>
      <Instrument number="1">
        <LowNote>60</LowNote><HighNote>60</HighNote>
        <Layers>
          <Layer number="1">
            <Active>True</Active>
            <SampleName>Piano_C3</SampleName>
            <SampleEnd>0</SampleEnd>
            <RootNote>61</RootNote>
          </Layer>
        </Layers>
      </Instrument>
    </Instruments>
  </Program>
</MPCVObject>`
	xpmPath := filepath.Join(dir, "piano.xpm")
	if err := os.WriteFile(xpmPath, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	slices, err := (&XPMReader{}).ReadPath(xpmPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
	if slices[0].TotalFrames != ext.TotalFrames {
		t.Fatalf("expected full file (%d frames), got %d", ext.TotalFrames, slices[0].TotalFrames)
	}
}

func TestXPMReader_SkipsInactiveAndMissingName(t *testing.T) {
	dir := t.TempDir()
	ext := delugeTestExtraction(1, 44100, 1)
	writeXPMTestWAV(t, filepath.Join(dir, "a.wav"), ext)

	data := `<MPCVObject><Program type="Keygroup"><ProgramName>P</ProgramName><Instruments>
  <Instrument number="1"><Layers>
    <Layer number="1"><Active>True</Active><SampleName>a</SampleName></Layer>
    <Layer number="2"><Active>False</Active><SampleName>missing</SampleName></Layer>
    <Layer number="3"><Active>True</Active></Layer>
  </Layers></Instrument>
</Instruments></Program></MPCVObject>`
	xpmPath := filepath.Join(dir, "p.xpm")
	if err := os.WriteFile(xpmPath, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	slices, err := (&XPMReader{}).ReadPath(xpmPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected inactive/empty layers to be skipped, got %d slices", len(slices))
	}
}

func TestXPMReader_ProbeAndInspect(t *testing.T) {
	data := []byte(`<MPCVObject><Program type="DRUM"><ProgramName>Kit</ProgramName><Instruments><Instrument number="1"><Layers><Layer number="1"><SampleName>a.wav</SampleName></Layer></Layers></Instrument></Instruments></Program></MPCVObject>`)

	reader := &XPMReader{}
	meta, err := reader.Probe(data)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if meta.Channels < 1 || meta.SampleRate < 1 {
		t.Fatalf("unexpected probe metadata: %+v", meta)
	}

	details := reader.Inspect(data)
	if details["format"] != "Akai MPC program" {
		t.Fatalf("unexpected format detail: %v", details["format"])
	}
	if details["program_type"] != "DRUM" {
		t.Fatalf("unexpected program type: %v", details["program_type"])
	}
	refs, _ := details["sample_references"].([]string)
	if len(refs) != 1 || refs[0] != "a.wav" {
		t.Fatalf("unexpected sample references: %v", refs)
	}

	if _, err := reader.Probe([]byte(`<kit><soundSources/></kit>`)); err == nil {
		t.Fatal("expected Deluge XML to be rejected by the XPM reader")
	}
}

func TestXPM_UnslicedRoundTrip(t *testing.T) {
	dir := t.TempDir()
	ext := delugeTestExtraction(1, 44100, 1)
	ext.CuePoints = nil

	writeXPMTestWAV(t, filepath.Join(dir, "one.wav"), ext)

	xpmPath := filepath.Join(dir, "one.xpm")
	f, err := os.Create(xpmPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := EncodeXPM(f, ext, "one.wav", "one"); err != nil {
		f.Close()
		t.Fatalf("EncodeXPM: %v", err)
	}
	f.Close()

	slices, err := (&XPMReader{}).ReadPath(xpmPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 1 || slices[0].TotalFrames != ext.TotalFrames {
		t.Fatalf("expected one full-length pad, got %d slices", len(slices))
	}
}

func TestXPMReader_ReadBytesNeedsPath(t *testing.T) {
	_, err := (&XPMReader{}).Read([]byte(`<MPCVObject/>`), 0)
	if err == nil || !strings.Contains(err.Error(), "read by path") {
		t.Fatalf("expected path requirement error, got %v", err)
	}
}
