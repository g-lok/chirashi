package engine

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/xml"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/g-lok/chirashi/internal/engine/rex2"
)

func testExtraction() *SliceExtraction {
	pcm := make([]float32, 44100*2) // 1 sec stereo @ 44100
	for i := range pcm {
		pcm[i] = 0.5
	}
	return &SliceExtraction{
		Metadata: RexMetadata{
			SampleRate: 44100,
			Channels:   2,
			BitDepth:   16,
		},
		Interleaved: pcm,
		TotalFrames: 44100,
		CuePoints: []WavCueMarker{
			{SliceID: 0, Position: 0, Label: "Slice 01"},
			{SliceID: 1, Position: 22050, Label: "Slice 02"},
		},
	}
}

func TestEncodeAIFF(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeAIFF(&buf, ext); err != nil {
		t.Fatalf("EncodeAIFF: %v", err)
	}
	data := buf.Bytes()
	if string(data[:4]) != "FORM" {
		t.Fatal("bad FORM magic")
	}
	if string(data[8:12]) != "AIFF" {
		t.Fatal("bad AIFF form type")
	}
	if !bytes.Contains(data, []byte("COMM")) {
		t.Fatal("missing COMM chunk")
	}
	if !bytes.Contains(data, []byte("SSND")) {
		t.Fatal("missing SSND chunk")
	}
	if !bytes.Contains(data, []byte("MARK")) {
		t.Fatal("missing MARK chunk (2 cue points)")
	}
}

func TestEncodeAIFF_NoCues(t *testing.T) {
	ext := testExtraction()
	ext.CuePoints = nil
	var buf bytes.Buffer
	if err := EncodeAIFF(&buf, ext); err != nil {
		t.Fatalf("EncodeAIFF: %v", err)
	}
	if bytes.Contains(buf.Bytes(), []byte("MARK")) {
		t.Fatal("MARK chunk present but no cue points")
	}
}

func TestEncodeXRNI(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeXRNI(&buf, ext, "test_instr"); err != nil {
		t.Fatalf("EncodeXRNI: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("zip reader: %v", err)
	}
	foundXML := false
	foundWAV := false
	for _, f := range zr.File {
		if f.Name == "Instrument.xml" {
			foundXML = true
			rc, _ := f.Open()
			data, _ := io.ReadAll(rc)
			rc.Close()
			if !strings.Contains(string(data), "<RenoiseInstrument") {
				t.Fatal("Instrument.xml missing RenoiseInstrument element")
			}
			if !strings.Contains(string(data), "<SliceMarker>") {
				t.Fatal("Instrument.xml missing slice markers")
			}
		}
		if strings.HasSuffix(f.Name, ".wav") {
			foundWAV = true
		}
	}
	if !foundXML {
		t.Fatal("missing Instrument.xml in XRNI")
	}
	if !foundWAV {
		t.Fatal("missing WAV in XRNI")
	}
}

func TestEncodeSimplerADV(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeSimplerADV(&buf, ext, "Samples/Imported/test.wav"); err != nil {
		t.Fatalf("EncodeSimplerADV: %v", err)
	}
	data := buf.Bytes()
	if len(data) < 2 || data[0] != 0x1f || data[1] != 0x8b {
		t.Fatal("not GZip")
	}
	gr, _ := gzip.NewReader(bytes.NewReader(data))
	defer gr.Close()
	xmlData, _ := io.ReadAll(gr)

	var doc struct {
		XMLName xml.Name `xml:"Ableton"`
		Simpler struct{} `xml:"OriginalSimpler"`
	}
	if err := xml.Unmarshal(xmlData, &doc); err != nil {
		t.Fatalf("not valid Ableton XML: %v", err)
	}
	if doc.XMLName.Local != "Ableton" {
		t.Fatal("root element not Ableton")
	}
}

func TestEncodeSimplerALS(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeSimplerALS(&buf, ext, "Samples/Imported/test.wav"); err != nil {
		t.Fatalf("EncodeSimplerALS: %v", err)
	}

	gr, _ := gzip.NewReader(&buf)
	defer gr.Close()
	xmlData, _ := io.ReadAll(gr)

	var doc struct {
		XMLName xml.Name `xml:"Ableton"`
		LiveSet struct{} `xml:"LiveSet"`
	}
	if err := xml.Unmarshal(xmlData, &doc); err != nil {
		t.Fatalf("not valid ALS XML: %v", err)
	}
	if doc.XMLName.Local != "Ableton" {
		t.Fatal("root element not Ableton")
	}
}

func TestEncodeDrumRackADG(t *testing.T) {
	ext := testExtraction()
	slices := splitExtractionIntoSlices(ext)

	var buf bytes.Buffer
	paths := []string{"Samples/Imported/pad_01.wav", "Samples/Imported/pad_02.wav"}
	if err := EncodeDrumRackADG(&buf, slices, paths, 36); err != nil {
		t.Fatalf("EncodeDrumRackADG: %v", err)
	}

	gr, _ := gzip.NewReader(&buf)
	defer gr.Close()
	xmlData, _ := io.ReadAll(gr)

	var doc struct {
		XMLName     xml.Name `xml:"Ableton"`
		GroupDevice struct{} `xml:"GroupDevicePreset"`
	}
	if err := xml.Unmarshal(xmlData, &doc); err != nil {
		t.Fatalf("not valid ADG XML: %v", err)
	}

	if !strings.Contains(string(xmlData), "DrumBranchPreset") {
		t.Fatal("missing DrumBranchPreset")
	}
	if !strings.Contains(string(xmlData), "DrumCell") {
		t.Fatal("missing DrumCell")
	}
	if !strings.Contains(string(xmlData), "ReceivingNote=\"36\"") {
		t.Fatal("missing base MIDI note")
	}
}

func TestEncodeCAF_RoundTrip(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeCAF(&buf, ext); err != nil {
		t.Fatal(err)
	}

	reader := &CAFReader{}
	slices, err := reader.Read(buf.Bytes(), 44100)
	if err != nil {
		t.Fatalf("CAF roundtrip read: %v", err)
	}
	if len(slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(slices))
	}
	if slices[0].Metadata.SampleRate != 44100 {
		t.Fatalf("expected 44100 sample rate, got %d", slices[0].Metadata.SampleRate)
	}
	if slices[0].Metadata.Channels != 2 {
		t.Fatalf("expected 2 channels, got %d", slices[0].Metadata.Channels)
	}
	if slices[0].Metadata.BitDepth != 16 {
		t.Fatalf("expected 16 bit depth, got %d", slices[0].Metadata.BitDepth)
	}
	// Verify total frames preserved
	totalFrames := 0
	for _, s := range slices {
		totalFrames += s.TotalFrames
	}
	if totalFrames != ext.TotalFrames {
		t.Fatalf("expected %d total frames, got %d", ext.TotalFrames, totalFrames)
	}
	// Verify PCM data preserved within rounding
	allPCM := make([]float32, 0, ext.TotalFrames*2)
	for _, s := range slices {
		allPCM = append(allPCM, s.Interleaved...)
	}
	for i := range ext.Interleaved {
		orig := int16(ext.Interleaved[i] * 32768)
		got := int16(allPCM[i] * 32768)
		if orig != got {
			t.Fatalf("sample %d: expected %d, got %d", i, orig, got)
		}
	}
}

func TestEncodeAIFF_RoundTrip(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeAIFF(&buf, ext); err != nil {
		t.Fatal(err)
	}

	reader := &AIFFReader{}
	slices, err := reader.Read(buf.Bytes(), 44100)
	if err != nil {
		t.Fatalf("AIFF roundtrip read: %v", err)
	}
	if len(slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(slices))
	}
	if slices[0].Metadata.SampleRate != 44100 {
		t.Fatalf("expected 44100 sample rate, got %d", slices[0].Metadata.SampleRate)
	}
	if slices[0].Metadata.Channels != 2 {
		t.Fatalf("expected 2 channels, got %d", slices[0].Metadata.Channels)
	}
	// Verify total frames preserved
	totalFrames := 0
	for _, s := range slices {
		totalFrames += s.TotalFrames
	}
	if totalFrames != ext.TotalFrames {
		t.Fatalf("expected %d total frames, got %d", ext.TotalFrames, totalFrames)
	}
	// Verify PCM data preserved within rounding
	allPCM := make([]float32, 0, ext.TotalFrames*2)
	for _, s := range slices {
		allPCM = append(allPCM, s.Interleaved...)
	}
	for i := range ext.Interleaved {
		orig := int16(ext.Interleaved[i] * 32768)
		got := int16(allPCM[i] * 32768)
		if orig != got {
			t.Fatalf("sample %d: expected %d, got %d", i, orig, got)
		}
	}
}

func TestEncodeXRNI_RoundTrip(t *testing.T) {
	ext := testExtraction()
	var xrniBuf bytes.Buffer
	if err := EncodeXRNI(&xrniBuf, ext, "roundtrip"); err != nil {
		t.Fatal(err)
	}

	reader := &XRNIReader{}
	slices, err := reader.Read(xrniBuf.Bytes(), 44100)
	if err != nil {
		t.Fatalf("XRNI roundtrip read: %v", err)
	}
	if len(slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(slices))
	}
}

func TestEncodeCAF(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeCAF(&buf, ext); err != nil {
		t.Fatalf("EncodeCAF: %v", err)
	}
	data := buf.Bytes()
	if string(data[:4]) != "caff" {
		t.Fatal("bad caff magic")
	}
	ver := binary.BigEndian.Uint16(data[4:6])
	if ver != 1 {
		t.Fatalf("expected version 1, got %d", ver)
	}
	if !bytes.Contains(data, []byte("desc")) {
		t.Fatal("missing desc chunk")
	}
	if !bytes.Contains(data, []byte("data")) {
		t.Fatal("missing data chunk")
	}
	if !bytes.Contains(data, []byte("info")) {
		t.Fatal("missing info chunk")
	}
	if !bytes.Contains(data, appleLoopMetaUUID) {
		t.Fatal("missing Apple Loop metadata UUID chunk")
	}
	if !bytes.Contains(data, appleLoopBeatMarkersUUID) {
		t.Fatal("missing Apple Loop beat markers UUID chunk")
	}
}

func TestEncodeCAF_NoCues(t *testing.T) {
	ext := testExtraction()
	ext.CuePoints = nil
	var buf bytes.Buffer
	if err := EncodeCAF(&buf, ext); err != nil {
		t.Fatalf("EncodeCAF: %v", err)
	}
	data := buf.Bytes()
	if !bytes.Contains(data, []byte("caff")) {
		t.Fatal("bad caff magic")
	}
	if !bytes.Contains(data, appleLoopBeatMarkersUUID) {
		t.Fatal("beat markers should still be written with end position")
	}
}

func TestEncodeCAF_16BitPCM(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeCAF(&buf, ext); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()

	descPos := bytes.Index(data, []byte("desc"))
	if descPos < 0 {
		t.Fatal("desc not found")
	}
	descSize := int64(binary.BigEndian.Uint64(data[descPos+4 : descPos+12]))
	if descSize < 32 {
		t.Fatalf("desc size %d", descSize)
	}
	sampleRateBits := binary.BigEndian.Uint64(data[descPos+12 : descPos+20])
	sr := int(math.Float64frombits(sampleRateBits))
	if sr != 44100 {
		t.Fatalf("expected 44100, got %d", sr)
	}
	formatID := string(data[descPos+20 : descPos+24])
	if formatID != "lpcm" {
		t.Fatalf("expected lpcm, got %s", formatID)
	}
	channels := int(binary.BigEndian.Uint32(data[descPos+36 : descPos+40]))
	if channels != 2 {
		t.Fatalf("expected 2 channels, got %d", channels)
	}
	bitDepth := int(binary.BigEndian.Uint32(data[descPos+40 : descPos+44]))
	if bitDepth != 16 {
		t.Fatalf("expected 16 bits, got %d", bitDepth)
	}
}

func TestEncodeAIFF_16BitPCM(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeAIFF(&buf, ext); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()

	commPos := bytes.Index(data, []byte("COMM"))
	if commPos < 0 {
		t.Fatal("COMM not found")
	}
	commSize := int(binary.BigEndian.Uint32(data[commPos+4 : commPos+8]))
	if commSize < 18 {
		t.Fatalf("COMM size %d", commSize)
	}
	channels := int(binary.BigEndian.Uint16(data[commPos+8 : commPos+10]))
	if channels != 2 {
		t.Fatalf("expected 2 channels, got %d", channels)
	}
	frameCount := int(binary.BigEndian.Uint32(data[commPos+10 : commPos+14]))
	if frameCount != 44100 {
		t.Fatalf("expected 44100 frames, got %d", frameCount)
	}
	bits := int(binary.BigEndian.Uint16(data[commPos+14 : commPos+16]))
	if bits != 16 {
		t.Fatalf("expected 16 bits, got %d", bits)
	}
}

func TestFileNameLimit(t *testing.T) {
	tests := []struct {
		format string
		limit  int
	}{
		{"xrni", 31},
		{"aif", 8},
		{"aif-op1", 8},
		{"adv", 255},
		{"als", 255},
		{"adg", 255},
		{"dt2pst", 12},
		{"eldrum", 16},
		{"deluge", 64},
	}
	for _, tt := range tests {
		got := fileNameLimit(tt.format)
		if got != tt.limit {
			t.Errorf("fileNameLimit(%q) = %d, want %d", tt.format, got, tt.limit)
		}
	}
}

func TestEncodeDT2_RoundTrip(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeDT2Preset(&buf, ext, "test_rt"); err != nil {
		t.Fatal(err)
	}

	reader := &DT2PSTReader{}
	slices, err := reader.Read(buf.Bytes(), 44100)
	if err != nil {
		t.Fatalf("DT2PST roundtrip read: %v", err)
	}
	if len(slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(slices))
	}
	if slices[0].Metadata.SampleRate != 44100 {
		t.Fatalf("expected 44100, got %d", slices[0].Metadata.SampleRate)
	}
	if slices[0].Metadata.Channels != 2 {
		t.Fatalf("expected 2 channels, got %d", slices[0].Metadata.Channels)
	}
	totalFrames := 0
	for _, s := range slices {
		totalFrames += s.TotalFrames
	}
	if totalFrames != ext.TotalFrames {
		t.Fatalf("expected %d total frames, got %d", ext.TotalFrames, totalFrames)
	}
}

func TestEncodeXY_RoundTrip(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeXYPreset(&buf, ext); err != nil {
		t.Fatal(err)
	}

	reader := &XYReader{}
	slices, err := reader.Read(buf.Bytes(), 44100)
	if err != nil {
		t.Fatalf("XY roundtrip read: %v", err)
	}
	if len(slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(slices))
	}
	if slices[0].Metadata.Channels != 2 {
		t.Fatalf("expected 2 channels, got %d", slices[0].Metadata.Channels)
	}
	// XY stores each slice as individual WAV; total sample count preserved
	totalSamples := 0
	for _, s := range slices {
		totalSamples += len(s.Interleaved)
	}
	if totalSamples != len(ext.Interleaved) {
		t.Fatalf("expected %d total samples, got %d", len(ext.Interleaved), totalSamples)
	}
}

func TestEncodeMultisample_Basic(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeMultisample(&buf, ext, "test_multisample", "Bass", 16); err != nil {
		t.Fatalf("EncodeMultisample: %v", err)
	}

	data := buf.Bytes()
	if len(data) < 22 {
		t.Fatal("archive too small")
	}

	reader := &MultisampleReader{}
	slices, err := reader.Read(data, 44100)
	if err != nil {
		t.Fatalf("Multisample roundtrip read: %v", err)
	}
	if len(slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(slices))
	}
	if slices[0].Metadata.Channels != 2 {
		t.Fatalf("expected 2 channels, got %d", slices[0].Metadata.Channels)
	}
}

func TestEncodeSP404_Basic(t *testing.T) {
	ext := testExtraction()
	dir := t.TempDir()

	if err := EncodeSP404(dir, ext, "test_kit", 16); err != nil {
		t.Fatalf("EncodeSP404: %v", err)
	}

	importDir := filepath.Join(dir, "ROLAND", "SP-404MK2", "IMPORT")
	files, err := os.ReadDir(importDir)
	if err != nil {
		t.Fatalf("read import dir: %v", err)
	}

	if len(files) != 2 {
		t.Fatalf("expected 2 pad files, got %d", len(files))
	}

	if !strings.HasPrefix(files[0].Name(), "A01_") {
		t.Fatalf("expected A01 prefix, got %s", files[0].Name())
	}
	if !strings.HasPrefix(files[1].Name(), "A02_") {
		t.Fatalf("expected A02 prefix, got %s", files[1].Name())
	}
}

func TestEncodePGM_Basic(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer

	if err := EncodePGM(&buf, ext, "test_pgm"); err != nil {
		t.Fatalf("EncodePGM: %v", err)
	}

	data := buf.Bytes()
	if len(data) < 16 {
		t.Fatal("PGM header too short")
	}
	if data[0] != 0x07 {
		t.Fatalf("expected 0x07 magic, got 0x%02x", data[0])
	}

	reader := &PGMReader{}
	meta, err := reader.Probe(data)
	if err != nil {
		t.Fatalf("PGM probe: %v", err)
	}
	if meta.SampleRate != 44100 {
		t.Fatalf("expected 44100, got %d", meta.SampleRate)
	}
}

func TestEncodeSXT_Basic(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer

	if err := EncodeSXT(&buf, ext, "test_sxt"); err != nil {
		t.Fatalf("EncodeSXT: %v", err)
	}

	data := buf.Bytes()
	if len(data) < 12 {
		t.Fatal("SXT header too short")
	}
	if string(data[:4]) != "FORM" {
		t.Fatalf("expected FORM magic, got %s", string(data[:4]))
	}

	reader := &SXTReader{}
	meta, err := reader.Probe(data)
	if err != nil {
		t.Fatalf("SXT probe: %v", err)
	}
	if meta.SampleRate != 44100 {
		t.Fatalf("expected 44100, got %d", meta.SampleRate)
	}
}

func TestEncodeOP1_Basic(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeOP1AIF(&buf, ext, "test_name", "test_cat"); err != nil {
		t.Fatalf("EncodeOP1AIF: %v", err)
	}
	data := buf.Bytes()
	if string(data[:4]) != "FORM" {
		t.Fatal("bad FORM magic")
	}
	if string(data[8:12]) != "AIFF" {
		t.Fatal("bad AIFF form type")
	}
	if !bytes.Contains(data, []byte("COMM")) {
		t.Fatal("missing COMM chunk")
	}
	if !bytes.Contains(data, []byte("SSND")) {
		t.Fatal("missing SSND chunk")
	}
	if !bytes.Contains(data, []byte("APPL")) {
		t.Fatal("missing APPL chunk")
	}
	if !bytes.Contains(data, []byte("op-1")) {
		t.Fatal("missing op-1 APPL signature")
	}
}

func TestEncodeEL_Basic(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeEL(&buf, ext, "test_name", "test_name.wav"); err != nil {
		t.Fatalf("EncodeEL: %v", err)
	}
	output := buf.String()
	if !strings.Contains(output, "ELEKTRON MULTI-SAMPLE") {
		t.Fatal("missing header")
	}
	if !strings.Contains(output, "[[key-zones]]") {
		t.Fatal("missing key-zones")
	}
	if !strings.Contains(output, "sample = 'test_name.wav'") {
		t.Fatal("mapping does not reference companion WAV")
	}
	if strings.Contains(output, "slice_01.wav") {
		t.Fatal("mapping still references a per-slice WAV that is never written")
	}
	if !strings.Contains(output, "trim-start = 22050") {
		t.Fatal("missing trim-start for second slice")
	}
	if !strings.Contains(output, "trim-end = 44100") {
		t.Fatal("missing exclusive trim-end for final slice")
	}
}

func TestEncodePTI_Basic(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodePTI(&buf, ext, "test_name"); err != nil {
		t.Fatalf("EncodePTI: %v", err)
	}
	data := buf.Bytes()
	if len(data) < 392 {
		t.Fatalf("PTI header too short: %d", len(data))
	}
	if data[0] != 'T' || data[1] != 'I' {
		t.Fatal("bad PTI magic")
	}
	if data[4] != 1 {
		t.Fatal("expected version 1")
	}
	// 392-byte header + PCM samples (44100*2 stereo int16)
	expectedPCM := 44100 * 2 * 2 // 44100 frames * 2 ch * 2 bytes
	if len(data)-392 != expectedPCM {
		t.Fatalf("expected %d PCM bytes, got %d", expectedPCM, len(data)-392)
	}
}

func TestEncodeOT_Basic(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeOT(&buf, ext, 140.0); err != nil {
		t.Fatalf("EncodeOT: %v", err)
	}
	data := buf.Bytes()
	if string(data[:4]) != "FORM" {
		t.Fatal("bad FORM magic")
	}
	if string(data[8:12]) != "DPS1" {
		t.Fatal("bad DPS1 form type")
	}
	if len(data) != 0x340 {
		t.Fatalf("expected 0x340 byte OT file, got %d", len(data))
	}
}

func TestDeviceMaxSlices(t *testing.T) {
	tests := map[string]int{
		"xrni":        92,
		"adg":         92,
		"aif":         0,
		"adv":         0,
		"pti":         48,
		"ot":          64,
		"xy":          24,
		"dt2pst":      64,
		"el":          64,
		"eldrum":      8,
		"deluge":      128,
		"bento":       128,
		"bento-kit":   16,
		"sp404":       160,
		"sp404mk2":    160,
		"pgm":         64,
		"sxt":         104,
		"nnxt":        104,
		"xpm":         128,
		"multisample": 104,
		"bw":          104,
		"rx2":         1024,
	}
	for format, want := range tests {
		if got := deviceMaxSlices[format]; got != want {
			t.Errorf("deviceMaxSlices[%q] = %d, want %d", format, got, want)
		}
	}
}

func TestCanonicalFormat(t *testing.T) {
	tests := map[string]string{
		"sp404mk2": "sp404",
		"nnxt":     "sxt",
		"bw":       "multisample",
		"simpler":  "adv",
		"txw":      "tx16w",
		"eldrum":   "eldrum",
		"bentokit": "bento-kit",
		" WAV ":    "wav",
	}
	for in, want := range tests {
		if got := canonicalFormat(in); got != want {
			t.Errorf("canonicalFormat(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEncodeSFZ(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeSFZ(&buf, ext, "test.wav"); err != nil {
		t.Fatalf("EncodeSFZ: %v", err)
	}
	output := buf.String()
	if !strings.Contains(output, "<region>") {
		t.Fatal("missing <region> tag")
	}
	if !strings.Contains(output, "sample=test.wav") {
		t.Fatal("missing sample path")
	}
	if !strings.Contains(output, "offset=22050") {
		t.Fatal("missing slice offset")
	}
}

func TestEncodeDecentSampler(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeDecentSampler(&buf, ext, "test.wav"); err != nil {
		t.Fatalf("EncodeDecentSampler: %v", err)
	}
	output := buf.String()
	if !strings.Contains(output, "<DecentSampler>") {
		t.Fatal("missing <DecentSampler> tag")
	}
	if !strings.Contains(output, "path=\"test.wav\"") {
		t.Fatal("missing sample path")
	}
	if !strings.Contains(output, "start=\"22050\"") {
		t.Fatal("missing slice start")
	}
}

func TestEncodeXPM(t *testing.T) {
	ext := testExtraction()
	var buf bytes.Buffer
	if err := EncodeXPM(&buf, ext, "test.wav", "test_prog"); err != nil {
		t.Fatalf("EncodeXPM: %v", err)
	}
	output := buf.String()
	if !strings.Contains(output, "<MPCVObject>") {
		t.Fatal("missing <MPCVObject> tag")
	}
	if !strings.Contains(output, "<ProgramName>test_prog</ProgramName>") {
		t.Fatal("missing program name")
	}
	if !strings.Contains(output, "<SampleStart>22050</SampleStart>") {
		t.Fatal("missing sample start tag")
	}
}

func TestOutputBaseNameSuffix(t *testing.T) {
	cfg := PipelineConfig{
		OutputDir: "/tmp/out",
	}

	// Single output case (totalFiles = 1)
	suffix := splitSuffix(0, 1, "wav", 255)
	if suffix != "" {
		t.Fatalf("expected empty suffix for single file, got %q", suffix)
	}

	baseName := outputBaseName("input.wav", cfg, suffix, "wav", "")
	expected := "/tmp/out/input"
	if baseName != expected {
		t.Errorf("expected %q, got %q", expected, baseName)
	}

	// Multiple output case (totalFiles = 2)
	suffix2 := splitSuffix(0, 2, "wav", 255)
	if suffix2 != "_01" {
		t.Fatalf("expected _01 suffix, got %q", suffix2)
	}

	baseName2 := outputBaseName("input.wav", cfg, suffix2, "wav", "")
	expected2 := "/tmp/out/input_01"
	if baseName2 != expected2 {
		t.Errorf("expected %q, got %q", expected2, baseName2)
	}

	// Double underscore case
	baseName3 := outputBaseName("input (special).wav", cfg, suffix2, "wav", "")
	// "input (special)" -> "input__special_" -> "input_special"
	// + "_01" -> "input_special_01"
	expected3 := "/tmp/out/input_special_01"
	if baseName3 != expected3 {
		t.Errorf("expected %q, got %q", expected3, baseName3)
	}
}

// seekBuffer adapts bytes.Buffer to io.WriteSeeker for sequential writers.
type seekBuffer struct{ *bytes.Buffer }

func (s seekBuffer) Seek(int64, int) (int64, error) { return 0, nil }

// pcmSamplesPerDepth returns signed PCM fixtures that are in range for a depth.
func pcmSamplesPerDepth(depth int) []int32 {
	switch depth {
	case 8:
		return []int32{0, 1, -1, 127, -128, 64, -64}
	case 24:
		return []int32{0, 1, -1, 8388607, -8388608, 33151, -33151, 123456}
	default:
		return []int32{0, 1, -1, 32767, -32768, 12345, -12345}
	}
}

// TestEncodeWavContainerPCMExact verifies that float samples produced by
// REX2 decoding are written back to WAV without losing a single LSB.
func TestEncodeWavContainerPCMExact(t *testing.T) {
	for _, depth := range []int{8, 16, 24} {
		samples := pcmSamplesPerDepth(depth)
		interleaved := make([]float32, len(samples))
		for i, s := range samples {
			interleaved[i] = rex2.PCMToFloat32(s, depth)
		}

		ext := &SliceExtraction{
			Metadata:    RexMetadata{SampleRate: 44100, Channels: 1, BitDepth: depth},
			Interleaved: interleaved,
			TotalFrames: len(samples),
		}

		buf := seekBuffer{bytes.NewBuffer(nil)}
		if err := EncodeWavContainer(buf, ext, depth); err != nil {
			t.Fatalf("depth=%d: EncodeWavContainer: %v", depth, err)
		}
		data := buf.Bytes()

		idx := bytes.Index(data, []byte("data"))
		if idx < 0 {
			t.Fatalf("depth=%d: no data chunk", depth)
		}
		payload := data[idx+8:]
		wantLen := len(samples) * (depth / 8)
		if len(payload) < wantLen {
			t.Fatalf("depth=%d: data chunk too short: %d < %d", depth, len(payload), wantLen)
		}

		for i, want := range samples {
			var got int32
			switch depth {
			case 8:
				got = int32(payload[i]) - 128
			case 24:
				b := payload[i*3 : i*3+3]
				got = int32(b[0]) | int32(b[1])<<8 | int32(b[2])<<16
				if got&0x800000 != 0 {
					got |= ^0xFFFFFF
				}
			default:
				got = int32(int16(binary.LittleEndian.Uint16(payload[i*2 : i*2+2])))
			}
			if got != want {
				t.Fatalf("depth=%d sample %d: got %d, want %d", depth, i, got, want)
			}
		}
	}
}

// TestEncodeWavContainer_OddDataPad verifies RIFF word alignment for 24-bit
// mono audio with an odd frame count. The following cue chunk must remain
// parseable; without a pad byte its ID shifts by one and markers vanish.
func TestEncodeWavContainer_OddDataPad(t *testing.T) {
	pcm := make([]float32, 101) // odd frames, mono => odd data size
	for i := range pcm {
		pcm[i] = float32(i) / 200.0
	}
	ext := &SliceExtraction{
		Metadata:    RexMetadata{SampleRate: 48000, Channels: 1, BitDepth: 24},
		CuePoints:   []WavCueMarker{{SliceID: 0, Position: 0}, {SliceID: 1, Position: 51}},
		Interleaved: pcm,
		TotalFrames: len(pcm),
	}

	var buf bytes.Buffer
	if err := EncodeWavContainer(&writeSeekBuffer{Buffer: &buf}, ext, 24); err != nil {
		t.Fatalf("EncodeWavContainer: %v", err)
	}

	slices, err := (&WAVReader{}).Read(buf.Bytes(), 0)
	if err != nil {
		t.Fatalf("WAVReader: %v", err)
	}
	if len(slices) != 2 {
		t.Fatalf("decoded %d slices, want 2 (cue chunk shifted?)", len(slices))
	}
	if slices[0].TotalFrames != 51 || slices[1].TotalFrames != 50 {
		t.Errorf("slice frames = %d/%d, want 51/50", slices[0].TotalFrames, slices[1].TotalFrames)
	}
}
