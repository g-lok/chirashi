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

func TestSanitizeBentoName(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"01. Clean Kit 01", "01 Clean Kit 01"},
		{"01. Very Long Bento Patch Name", "01 Very Long Bento"},
		{"  spaced   name  ", "spaced name"},
		{"a/b\\c:d*e?f\"g<h>i|j", "a b c d e f g h i"},
		{"", "chirashi_patch"},
		{"...", "chirashi_patch"},
		{"Amen, Brother (ver.1)", "Amen, Brother (ver"},
	}
	for _, tc := range tests {
		if got := sanitizeBentoPatchName(tc.in); got != tc.want {
			t.Errorf("sanitizeBentoPatchName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEncodeBentoPatch_RoundTripAndNameQuirks(t *testing.T) {
	dir := t.TempDir()
	ext := delugeTestExtraction(4, 48000, 2)

	// Bento hardware truncates at '.' and clips past 18 chars.
	if err := EncodeBentoPatch(dir, ext, "01. Very Long Bento Patch Name"); err != nil {
		t.Fatalf("EncodeBentoPatch: %v", err)
	}

	slicerRoot := filepath.Join(dir, "UserPatches", "Slicer")
	entries, err := os.ReadDir(slicerRoot)
	if err != nil {
		t.Fatalf("ReadDir Slicer: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d patch folders, want 1", len(entries))
	}
	folderName := entries[0].Name()
	if len(folderName) > bentoNameLimit {
		t.Errorf("folder name %q length = %d, exceeds limit %d", folderName, len(folderName), bentoNameLimit)
	}
	if strings.Contains(folderName, ".") {
		t.Errorf("folder name %q contains period", folderName)
	}
	if want := "01 Very Long Bento"; folderName != want {
		t.Errorf("folder name = %q, want %q (periods dropped, spaces kept)", folderName, want)
	}

	patchPath := filepath.Join(slicerRoot, folderName, "patch.xml")
	slices, err := (&BlackboxReader{}).ReadPath(patchPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 4 {
		t.Fatalf("got %d slices, want 4", len(slices))
	}
}

func TestEncodeBentoKit_RoundTripAndLimit(t *testing.T) {
	dir := t.TempDir()
	ext := delugeTestExtraction(4, 48000, 2)

	if err := EncodeBentoKit(dir, ext, "01. Bento Kit Long Name"); err != nil {
		t.Fatalf("EncodeBentoKit: %v", err)
	}

	kitRoot := filepath.Join(dir, "UserPatches", "OneShots")
	entries, err := os.ReadDir(kitRoot)
	if err != nil {
		t.Fatalf("ReadDir OneShots: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d kit folders, want 1", len(entries))
	}
	folderName := entries[0].Name()
	if len(folderName) > bentoNameLimit || strings.Contains(folderName, ".") {
		t.Errorf("invalid Bento kit folder name %q", folderName)
	}

	patchPath := filepath.Join(kitRoot, folderName, "patch.xml")
	xmlData, err := os.ReadFile(patchPath)
	if err != nil {
		t.Fatalf("read patch.xml: %v", err)
	}
	xmlText := string(xmlData)
	for _, want := range []string{
		`<track type="samtrack">`,
		`cellname="Track 1"`,
		`<cell type="saminst">`,
		`celldisppos="0"`,
		`celldisppos="3"`,
		`filename="slice01.wav"`,
		`filename="slice04.wav"`,
		`notestepcount="16"`,
		`<slices/>`,
	} {
		if !strings.Contains(xmlText, want) {
			t.Errorf("kit patch.xml missing %q", want)
		}
	}
	// samtrack factory schema: no blackbox-only attributes.
	for _, unwanted := range []string{"velscreentrig", "trkgain", "trkpan"} {
		if strings.Contains(xmlText, unwanted) {
			t.Errorf("kit patch.xml contains non-Bento attribute %q", unwanted)
		}
	}

	reader := &BlackboxReader{}
	details := reader.Inspect(xmlData)
	if details["preset_type"] != "one-shot" {
		t.Errorf("preset_type = %v, want one-shot", details["preset_type"])
	}

	slices, err := reader.ReadPath(patchPath, 0)
	if err != nil {
		t.Fatalf("ReadPath: %v", err)
	}
	if len(slices) != 4 {
		t.Fatalf("got %d slices, want 4", len(slices))
	}
	for i, slice := range slices {
		want := float32(i+1) / float32(len(slices)+1)
		if diff := slice.Interleaved[0] - want; diff > 1e-6 || diff < -1e-6 {
			t.Errorf("slice %d level = %f, want %f", i, slice.Interleaved[0], want)
		}
	}

	// Over 16 pads must error rather than silently truncate.
	tooMany := delugeTestExtraction(bentoKitMaxPads+1, 48000, 1)
	if err := EncodeBentoKit(t.TempDir(), tooMany, "OverLimit"); err == nil {
		t.Fatal("expected error above 16-pad Bento kit limit")
	}
}

func TestBlackboxReader_InterleavedOneShotCellOrder(t *testing.T) {
	dir := t.TempDir()
	for i, name := range []string{"pad0.wav", "pad1.wav", "pad8.wav", "pad9.wav"} {
		ext := delugeTestExtraction(1, 48000, 1)
		for j := range ext.Interleaved {
			ext.Interleaved[j] = float32(i+1) * 0.1
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := EncodeWavContainer(f, ext, 24); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}

	// Factory one-shot kits and blackbook write pads in interleaved row order: 8, 0, 9, 1...
	preset := `<document>
    <session version="1">
        <track type="samtrack">
            <params cellname="Track 1"/>
            <cell type="saminst"><params celldisppos="8"/></cell>
            <cell type="samasst"><params filename="pad8.wav"/></cell>
            <cell type="saminst"><params celldisppos="0"/></cell>
            <cell type="samasst"><params filename="pad0.wav"/></cell>
            <cell type="saminst"><params celldisppos="9"/></cell>
            <cell type="samasst"><params filename="pad9.wav"/></cell>
            <cell type="saminst"><params celldisppos="1"/></cell>
            <cell type="samasst"><params filename="pad1.wav"/></cell>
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
	if len(slices) != 4 {
		t.Fatalf("got %d slices, want 4", len(slices))
	}
	wantLabels := []string{"pad0", "pad1", "pad8", "pad9"}
	for i, want := range wantLabels {
		if got := slices[i].CuePoints[0].Label; got != want {
			t.Errorf("pad %d label = %q, want %q", i, got, want)
		}
	}
}
