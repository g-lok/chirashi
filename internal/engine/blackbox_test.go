package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEncodeBlackboxPatch_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	ext := delugeTestExtraction(3, 44100, 2)

	if err := EncodeBlackboxPatch(dir, ext, "Amen Break"); err != nil {
		t.Fatalf("EncodeBlackboxPatch: %v", err)
	}

	patchPath := filepath.Join(dir, "UserPatches", "Slicer", "Amen_Break", "patch.xml")
	xmlData, err := os.ReadFile(patchPath)
	if err != nil {
		t.Fatalf("read patch.xml: %v", err)
	}
	xmlText := string(xmlData)
	for _, want := range []string{
		"<document>",
		`<session version="1">`,
		`<track type="slicertrack">`,
		`uiPlayMode="1"`,
		`<cell type="noteseq">`,
		`<cell type="slicer">`,
		`<cell type="samasst">`,
		`filename="Amen_Break.wav"`,
		`samlen="6615"`,
		`<slice pos="0"/>`,
		`<slice pos="2205"/>`,
		`<slice pos="4410"/>`,
	} {
		if !strings.Contains(xmlText, want) {
			t.Errorf("patch.xml missing %q", want)
		}
	}
	if !strings.HasPrefix(xmlText, "\xEF\xBB\xBF<?xml") {
		t.Error("patch.xml should start with a UTF-8 BOM and XML declaration")
	}

	wavPath := filepath.Join(dir, "UserPatches", "Slicer", "Amen_Break", "Amen_Break.wav")
	if _, err := os.Stat(wavPath); err != nil {
		t.Fatalf("missing companion WAV: %v", err)
	}

	reader := &BlackboxReader{}
	slices, err := reader.ReadPath(patchPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 3 {
		t.Fatalf("got %d slices, want 3", len(slices))
	}
	if got := slices[0].Metadata.SampleRate; got != 44100 {
		t.Errorf("sample rate = %d, want 44100", got)
	}
	if got := slices[0].Metadata.BitDepth; got != 24 {
		t.Errorf("bit depth = %d, want 24", got)
	}

	total := 0
	for i, slice := range slices {
		if slice.TotalFrames != 2205 {
			t.Errorf("slice %d frames = %d, want 2205", i, slice.TotalFrames)
		}
		total += slice.TotalFrames
	}
	if total != ext.TotalFrames {
		t.Errorf("round-trip frames = %d, want %d", total, ext.TotalFrames)
	}

	// Each slice carries a distinct constant level; 24-bit PCM must preserve it.
	for i, slice := range slices {
		want := float32(i+1) / float32(len(slices)+1)
		if diff := slice.Interleaved[0] - want; diff > 1e-6 || diff < -1e-6 {
			t.Errorf("slice %d level = %f, want %f", i, slice.Interleaved[0], want)
		}
	}
}

func TestEncodeBlackboxPatch_Limit(t *testing.T) {
	dir := t.TempDir()
	ext := delugeTestExtraction(blackboxMaxSlices+1, 48000, 1)
	err := EncodeBlackboxPatch(dir, ext, "Too Many")
	if err == nil {
		t.Fatal("expected an error above the blackbox slice limit")
	}
	if !strings.Contains(err.Error(), "129") || !strings.Contains(err.Error(), "128") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestEncodeBlackboxPatch_NoCueIsOneSlice(t *testing.T) {
	dir := t.TempDir()
	ext := delugeTestExtraction(1, 48000, 1)
	ext.CuePoints = nil

	if err := EncodeBlackboxPatch(dir, ext, "One Shot"); err != nil {
		t.Fatalf("EncodeBlackboxPatch: %v", err)
	}
	patchPath := filepath.Join(dir, "UserPatches", "Slicer", "One_Shot", "patch.xml")
	xmlData, err := os.ReadFile(patchPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(xmlData), `<slice pos="0"/>`) {
		t.Error("expected a single slice at frame 0")
	}
}

func TestBlackboxReader_LegacyAsset(t *testing.T) {
	dir := t.TempDir()
	wavPath := filepath.Join(dir, "pad.wav")
	f, err := os.Create(wavPath)
	if err != nil {
		t.Fatal(err)
	}
	ext := delugeTestExtraction(1, 44100, 1)
	if err := EncodeWavContainer(f, ext, 16); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	preset := `<document>
    <session version="1">
        <cell type="asset" filename="pad.wav">
            <params rootnote="36" keyrangebottom="36" keyrangetop="36"/>
        </cell>
    </session>
</document>`
	presetPath := filepath.Join(dir, "preset.xml")
	if err := os.WriteFile(presetPath, []byte(preset), 0o644); err != nil {
		t.Fatal(err)
	}

	slices, err := (&BlackboxReader{}).ReadPath(presetPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("got %d slices, want 1", len(slices))
	}
	if slices[0].TotalFrames != ext.TotalFrames {
		t.Errorf("frames = %d, want %d", slices[0].TotalFrames, ext.TotalFrames)
	}
}

func TestBlackboxReader_Trim(t *testing.T) {
	dir := t.TempDir()
	wavPath := filepath.Join(dir, "long.wav")
	f, err := os.Create(wavPath)
	if err != nil {
		t.Fatal(err)
	}
	ext := delugeTestExtraction(1, 48000, 1)
	if err := EncodeWavContainer(f, ext, 24); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	preset := `<document>
    <session version="1">
        <cell type="samasst">
            <params filename="long.wav" samstart="100" samlen="500"/>
        </cell>
    </session>
</document>`
	presetPath := filepath.Join(dir, "patch.xml")
	if err := os.WriteFile(presetPath, []byte(preset), 0o644); err != nil {
		t.Fatal(err)
	}

	slices, err := (&BlackboxReader{}).ReadPath(presetPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 1 || slices[0].TotalFrames != 500 {
		t.Fatalf("trim = %d frames, want 500", slices[0].TotalFrames)
	}
}

func TestBlackboxReader_ProbeAndInspect(t *testing.T) {
	dir := t.TempDir()
	ext := delugeTestExtraction(2, 48000, 1)
	if err := EncodeBlackboxPatch(dir, ext, "Probe Me"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "UserPatches", "Slicer", "Probe_Me", "patch.xml"))
	if err != nil {
		t.Fatal(err)
	}

	reader := &BlackboxReader{}
	meta, err := reader.Probe(data)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if meta.SampleRate != blackboxSampleRate || meta.BitDepth != blackboxBitDepth {
		t.Errorf("unexpected metadata: %+v", meta)
	}

	details := reader.Inspect(data)
	if details["format"] != "1010music Blackbox preset" {
		t.Errorf("format = %v", details["format"])
	}
	if details["preset_type"] != "slicer" {
		t.Errorf("preset_type = %v", details["preset_type"])
	}
}

func TestBlackboxReader_ModernOneShotBackslash(t *testing.T) {
	dir := t.TempDir()
	wavPath := filepath.Join(dir, "Kick.WAV")
	f, err := os.Create(wavPath)
	if err != nil {
		t.Fatal(err)
	}
	ext := delugeTestExtraction(1, 44100, 1)
	if err := EncodeWavContainer(f, ext, 16); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	preset := `<document>
    <session version="1">
        <track type="samtrack">
            <params cellname="Drums"/>
            <cell type="saminst"><params cellmode="0"/></cell>
            <cell type="samasst"><params filename="Drums\Kick.WAV" samstart="0" samlen="0"/></cell>
        </track>
    </session>
</document>`
	presetPath := filepath.Join(dir, "patch.xml")
	if err := os.WriteFile(presetPath, []byte(preset), 0o644); err != nil {
		t.Fatal(err)
	}

	slices, err := (&BlackboxReader{}).ReadPath(presetPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("got %d slices, want 1", len(slices))
	}
	if slices[0].TotalFrames != ext.TotalFrames {
		t.Errorf("frames = %d, want %d", slices[0].TotalFrames, ext.TotalFrames)
	}
	if slices[0].CuePoints[0].Label != "Drums" {
		t.Errorf("label = %q, want track name", slices[0].CuePoints[0].Label)
	}
}

func TestBlackboxReader_MultisampleZones(t *testing.T) {
	dir := t.TempDir()
	wavPath := filepath.Join(dir, "multi.wav")
	f, err := os.Create(wavPath)
	if err != nil {
		t.Fatal(err)
	}
	ext := delugeTestExtraction(1, 48000, 1)
	if err := EncodeWavContainer(f, ext, 24); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	preset := `<document>
    <session version="1">
        <track type="multisamtrack">
            <params cellname="Keys"/>
            <cell type="saminst"><params multisammode="1"/></cell>
            <cell type="samasst"><params filename="multi.wav" samstart="0" samlen="500" rootnote="60" keyrangebottom="0" keyrangetop="59"/></cell>
            <cell type="samasst"><params filename="multi.wav" samstart="500" samlen="500" rootnote="72" keyrangebottom="60" keyrangetop="127"/></cell>
        </track>
    </session>
</document>`
	presetPath := filepath.Join(dir, "patch.xml")
	if err := os.WriteFile(presetPath, []byte(preset), 0o644); err != nil {
		t.Fatal(err)
	}

	slices, err := (&BlackboxReader{}).ReadPath(presetPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 2 {
		t.Fatalf("got %d slices, want 2", len(slices))
	}
	for i, slice := range slices {
		if slice.TotalFrames != 500 {
			t.Errorf("zone %d frames = %d, want 500", i, slice.TotalFrames)
		}
	}
}

func TestDetectReaderFor_XMLDisambiguation(t *testing.T) {
	dir := t.TempDir()
	ext := delugeTestExtraction(1, 48000, 1)
	if err := EncodeBlackboxPatch(dir, ext, "Dispatch"); err != nil {
		t.Fatal(err)
	}
	blackboxData, err := os.ReadFile(filepath.Join(dir, "UserPatches", "Slicer", "Dispatch", "patch.xml"))
	if err != nil {
		t.Fatal(err)
	}

	delugeData := []byte(`<kit><soundSources><sound name="Pad"><osc1 type="sample" fileName="slice01.wav"/></sound></soundSources></kit>`)

	if got := DetectReaderFor(".xml", blackboxData); got == nil {
		t.Fatal("no reader for blackbox XML")
	} else if _, ok := got.(*BlackboxReader); !ok {
		t.Errorf("blackbox XML resolved to %T", got)
	}

	if got := DetectReaderFor(".xml", delugeData); got == nil {
		t.Fatal("no reader for Deluge XML")
	} else if _, ok := got.(*DelugeReader); !ok {
		t.Errorf("Deluge XML resolved to %T", got)
	}

	// Probes must be mutually exclusive.
	if _, err := (&BlackboxReader{}).Probe(delugeData); err == nil {
		t.Error("BlackboxReader accepted a Deluge kit")
	}
	if _, err := (&DelugeReader{}).Probe(blackboxData); err == nil {
		t.Error("DelugeReader accepted a blackbox preset")
	}
}
