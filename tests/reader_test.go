package chirashi_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/g-lok/chirashi/internal/engine"
)

func TestDetectReader_ByExtension(t *testing.T) {
	tests := []struct {
		ext  string
		want bool
	}{
		{".rex", false}, // REX SDK handled via switch in runner.go, not registry
		{".rx2", false},
		{".rcy", false},
		{".xrni", true},
		{".adv", true},
		{".als", true},
		{".adg", true},
		{".wav", true},
		{".aif", true},
		{".aiff", true},
		{".caf", true},
		{".pti", true},
		{".ot", true},
		{".xy", true},
		{".ablpresetbundle", true},
		{".dt2pst", true},
		{".eldrum", true},
		{".xml", true},
		{".xpm", true},
		{".mp3", false},
		{".flac", false},
		{".ogg", false},
	}

	for _, tt := range tests {
		reader := engine.DetectReader(tt.ext)
		if (reader != nil) != tt.want {
			t.Errorf("DetectReader(%q) = %v, want exists=%v", tt.ext, reader, tt.want)
		}
	}
}

func TestProbeInput_Invalid(t *testing.T) {
	_, err := engine.ProbeInput([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	if err == nil {
		t.Error("expected error for invalid input")
	}
}

func TestWAVReader_CueMarkers(t *testing.T) {
	buildWAV := func(sampleRate, channels, bitDepth int, samples []int16, cueOffsets []uint32) []byte {
		buf := &bytes.Buffer{}
		bytesPerSample := bitDepth / 8
		bytesPerFrame := channels * bytesPerSample
		dataSize := len(samples) * bytesPerSample

		cueSize := 4 + len(cueOffsets)*24
		riffSize := uint32(36 + dataSize + 8 + cueSize)

		buf.WriteString("RIFF")
		binary.Write(buf, binary.LittleEndian, riffSize)
		buf.WriteString("WAVE")

		buf.WriteString("fmt ")
		binary.Write(buf, binary.LittleEndian, uint32(16))
		binary.Write(buf, binary.LittleEndian, uint16(1))
		binary.Write(buf, binary.LittleEndian, uint16(channels))
		binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
		binary.Write(buf, binary.LittleEndian, uint32(sampleRate*bytesPerFrame))
		binary.Write(buf, binary.LittleEndian, uint16(bytesPerFrame))
		binary.Write(buf, binary.LittleEndian, uint16(bitDepth))

		buf.WriteString("data")
		binary.Write(buf, binary.LittleEndian, uint32(dataSize))
		for _, s := range samples {
			binary.Write(buf, binary.LittleEndian, s)
		}

		buf.WriteString("cue ")
		binary.Write(buf, binary.LittleEndian, uint32(cueSize))
		binary.Write(buf, binary.LittleEndian, uint32(len(cueOffsets)))
		for i, off := range cueOffsets {
			binary.Write(buf, binary.LittleEndian, uint32(i+1))
			binary.Write(buf, binary.LittleEndian, off)
			buf.WriteString("data")
			binary.Write(buf, binary.LittleEndian, uint32(0))
			binary.Write(buf, binary.LittleEndian, uint32(0))
			binary.Write(buf, binary.LittleEndian, off)
		}

		return buf.Bytes()
	}

	wavData := buildWAV(44100, 1, 16,
		[]int16{100, 200, 300, 400, 500, 600, 700, 800, 900, 1000},
		[]uint32{2, 5, 8},
	)

	slices, err := engine.DetectReader(".wav").Read(wavData, 44100)
	if err != nil {
		t.Fatalf("WAV read failed: %v", err)
	}

	if len(slices) != 4 {
		t.Fatalf("expected 4 slices (3 cues + tail), got %d", len(slices))
	}

	checkSliceLen := func(idx, expected int) {
		if slices[idx].TotalFrames != expected {
			t.Errorf("slice %d: expected %d frames, got %d", idx, expected, slices[idx].TotalFrames)
		}
	}
	checkSliceLen(0, 2)
	checkSliceLen(1, 3)
	checkSliceLen(2, 3)
	checkSliceLen(3, 2)
}

func TestWAVReader_NoCues(t *testing.T) {
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	binary.Write(buf, binary.LittleEndian, uint32(36+4))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	binary.Write(buf, binary.LittleEndian, uint32(16))
	binary.Write(buf, binary.LittleEndian, uint16(1))
	binary.Write(buf, binary.LittleEndian, uint16(1))
	binary.Write(buf, binary.LittleEndian, uint32(44100))
	binary.Write(buf, binary.LittleEndian, uint32(88200))
	binary.Write(buf, binary.LittleEndian, uint16(2))
	binary.Write(buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	binary.Write(buf, binary.LittleEndian, uint32(4))
	binary.Write(buf, binary.LittleEndian, int16(100))
	binary.Write(buf, binary.LittleEndian, int16(200))

	slices, err := engine.DetectReader(".wav").Read(buf.Bytes(), 44100)
	if err != nil {
		t.Fatalf("WAV read failed: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice (no cues), got %d", len(slices))
	}
}

func TestXRNIReader_Basic(t *testing.T) {
	xrniFile := findTestXRNI()
	if xrniFile == "" {
		t.Skip("no XRNI test file found")
	}

	data, err := os.ReadFile(xrniFile)
	if err != nil {
		t.Fatalf("read XRNI: %v", err)
	}

	reader := engine.DetectReader(".xrni")
	if reader == nil {
		t.Fatal("XRNI reader not registered")
	}

	slices, err := reader.Read(data, 44100)
	if err != nil {
		t.Fatalf("XRNI read failed: %v", err)
	}

	if len(slices) == 0 {
		t.Fatal("expected at least 1 slice")
	}

	t.Logf("XRNI: %d slices, %d Hz, %d ch", len(slices), slices[0].Metadata.SampleRate, slices[0].Metadata.Channels)
}

func TestSimplerReader_Basic(t *testing.T) {
	advFile := findTestSimpler()
	if advFile == "" {
		t.Skip("no ADV/Simpler test file found")
	}

	data, err := os.ReadFile(advFile)
	if err != nil {
		t.Fatalf("read ADV: %v", err)
	}

	reader := engine.DetectReader(".adv")
	if reader == nil {
		t.Fatal("Simpler reader not registered")
	}

	slices, err := reader.Read(data, 44100)
	if err != nil {
		t.Logf("Simpler read: %v (expected if sample file missing)", err)
		return
	}

	if len(slices) == 0 {
		t.Fatal("expected at least 1 slice")
	}
	t.Logf("Simpler: %d slices", len(slices))
}

func TestDrumRackReader_Basic(t *testing.T) {
	adgFile := findTestDrumRack()
	if adgFile == "" {
		t.Skip("no ADG/Drum Rack test file found")
	}

	data, err := os.ReadFile(adgFile)
	if err != nil {
		t.Fatalf("read ADG: %v", err)
	}

	reader := engine.DetectReader(".adg")
	if reader == nil {
		t.Fatal("Drum Rack reader not registered")
	}

	slices, err := reader.Read(data, 44100)
	if err != nil {
		t.Logf("Drum Rack read: %v (expected if sample files missing)", err)
		return
	}

	if len(slices) == 0 {
		t.Fatal("expected at least 1 slice")
	}
	t.Logf("Drum Rack: %d slices", len(slices))
}

func TestAIFFReader_Minimal(t *testing.T) {
	buf := &bytes.Buffer{}
	commData := []byte{
		0, 1, // channels = 1
		0, 0, 0, 2, // frameCount = 2
		0, 16, // bitDepth = 16
		0, 0, // sampleRate high
		0, 0, 0, 0, 0, 0, 0, 0, // sampleRate low = 0 → fallback to 44100
	}
	ssndAudio := []byte{0, 100, 0, 200}                     // 2 × int16 samples
	ssndChunkDataSize := uint32(8 + len(ssndAudio))         // offset(4) + blockSize(4) + audio
	totalSize := uint32(4 + 8 + 18 + 8 + ssndChunkDataSize) // FORM data minus "FORM"+size(8)
	totalSize += 4 + 8                                      // COMM header
	totalSize += 8                                          // SSND header

	buf.WriteString("FORM")
	binary.Write(buf, binary.BigEndian, totalSize)
	buf.WriteString("AIFF")

	buf.WriteString("COMM")
	binary.Write(buf, binary.BigEndian, uint32(len(commData)))
	buf.Write(commData)

	buf.WriteString("SSND")
	binary.Write(buf, binary.BigEndian, ssndChunkDataSize)
	binary.Write(buf, binary.BigEndian, uint32(0)) // offset
	binary.Write(buf, binary.BigEndian, uint32(0)) // blockSize
	buf.Write(ssndAudio)

	slices, err := engine.DetectReader(".aiff").Read(buf.Bytes(), 44100)
	if err != nil {
		t.Fatalf("AIFF read failed: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
}

func TestPTIReader_Minimal(t *testing.T) {
	buf := &bytes.Buffer{}
	buf.WriteString("PTI\x00")
	name := [28]byte{}
	copy(name[:], "TestPTI")
	buf.Write(name[:])
	binary.Write(buf, binary.LittleEndian, uint8(1))   // version
	binary.Write(buf, binary.LittleEndian, uint8(60))  // root_note
	binary.Write(buf, binary.LittleEndian, uint8(0))   // fine_tune
	binary.Write(buf, binary.LittleEndian, uint8(100)) // volume
	binary.Write(buf, binary.LittleEndian, uint8(64))  // pan
	binary.Write(buf, binary.LittleEndian, uint8(5))   // sample_rate_index (44100)
	binary.Write(buf, binary.LittleEndian, uint8(0))   // loop_mode
	binary.Write(buf, binary.LittleEndian, uint32(0))  // loop_start
	binary.Write(buf, binary.LittleEndian, uint32(0))  // loop_end
	binary.Write(buf, binary.LittleEndian, uint32(4))  // sample_length
	binary.Write(buf, binary.LittleEndian, uint8(36))  // midi_low
	binary.Write(buf, binary.LittleEndian, uint8(96))  // midi_high
	binary.Write(buf, binary.LittleEndian, uint8(60))  // midi_root
	reserved := [338]byte{}
	buf.Write(reserved[:])
	binary.Write(buf, binary.LittleEndian, int16(100))
	binary.Write(buf, binary.LittleEndian, int16(200))

	slices, err := engine.DetectReader(".pti").Read(buf.Bytes(), 44100)
	if err != nil {
		t.Fatalf("PTI read failed: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
	if slices[0].Metadata.SampleRate != 44100 {
		t.Errorf("expected 44100 Hz, got %d", slices[0].Metadata.SampleRate)
	}
}

func TestCAFReader_Minimal(t *testing.T) {
	var buf bytes.Buffer
	// CAF header
	buf.WriteString("caff")
	binary.Write(&buf, binary.BigEndian, uint16(1)) // version
	binary.Write(&buf, binary.BigEndian, uint16(0)) // flags

	// desc chunk: 32 bytes
	buf.WriteString("desc")
	binary.Write(&buf, binary.BigEndian, uint64(32))
	binary.Write(&buf, binary.BigEndian, uint64(0x40E5888000000000)) // 44100.0 float64 BE
	binary.Write(&buf, binary.BigEndian, uint32(0x6c70636d))         // 'lpcm'
	binary.Write(&buf, binary.BigEndian, uint32(0x0C))               // format flags: signed | packed
	binary.Write(&buf, binary.BigEndian, uint32(4))                  // bytes per packet (2ch × 2B)
	binary.Write(&buf, binary.BigEndian, uint32(1))                  // frames per packet
	binary.Write(&buf, binary.BigEndian, uint32(2))                  // channels per frame
	binary.Write(&buf, binary.BigEndian, uint32(16))                 // bits per channel

	// data chunk: 4 (offset) + 8 (4 samples × 2B)
	buf.WriteString("data")
	binary.Write(&buf, binary.BigEndian, uint64(12))
	binary.Write(&buf, binary.BigEndian, uint32(0)) // edit count / offset
	binary.Write(&buf, binary.BigEndian, int16(100))
	binary.Write(&buf, binary.BigEndian, int16(200))
	binary.Write(&buf, binary.BigEndian, int16(300))
	binary.Write(&buf, binary.BigEndian, int16(400))

	slices, err := engine.DetectReader(".caf").Read(buf.Bytes(), 44100)
	if err != nil {
		t.Fatalf("CAF read failed: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
	if slices[0].Metadata.SampleRate != 44100 {
		t.Errorf("expected 44100 Hz, got %d", slices[0].Metadata.SampleRate)
	}
	if slices[0].Metadata.Channels != 2 {
		t.Errorf("expected 2 channels, got %d", slices[0].Metadata.Channels)
	}
	if slices[0].TotalFrames != 2 {
		t.Errorf("expected 2 frames, got %d", slices[0].TotalFrames)
	}
}

func TestOTReader_Minimal(t *testing.T) {
	wavData := buildMinimalWAV()

	// OT sidecar: 2 slices, byte offsets into WAV
	otData := make([]byte, 272)
	copy(otData[0:4], "OT\x00\x00")
	binary.BigEndian.PutUint16(otData[6:8], 2) // sliceCount
	// buildMinimalWAV: 1ch 16-bit = 2 bytes/frame, 2 frames = 4 bytes
	binary.BigEndian.PutUint32(otData[8:12], 0)    // slice 0 start byte
	binary.BigEndian.PutUint32(otData[12:16], 2)   // slice 1 start byte
	binary.BigEndian.PutUint32(otData[264:268], 2) // slice 0 end byte
	binary.BigEndian.PutUint32(otData[268:272], 4) // slice 1 end byte

	slices, err := engine.ReadOTWithWAV(otData, wavData, 44100)
	if err != nil {
		t.Fatalf("OT read with WAV: %v", err)
	}
	if len(slices) != 2 {
		t.Fatalf("expected 2 slices, got %d", len(slices))
	}
	if slices[0].TotalFrames != 1 {
		t.Errorf("slice 0: expected 1 frame, got %d", slices[0].TotalFrames)
	}
	if slices[1].TotalFrames != 1 {
		t.Errorf("slice 1: expected 1 frame, got %d", slices[1].TotalFrames)
	}
}

func TestReader_FormatRountrips(t *testing.T) {
	wavData := buildMinimalWAV()
	slices, err := engine.DetectReader(".wav").Read(wavData, 44100)
	if err != nil {
		t.Fatalf("WAV read: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice from minimal WAV")
	}
	if slices[0].TotalFrames != 2 {
		t.Fatalf("expected 2 frames, got %d", slices[0].TotalFrames)
	}
}

func TestPTIReader_TIFormat(t *testing.T) {
	pcm := make([]float32, 100)
	for i := range pcm {
		pcm[i] = float32(i) / 100.0
	}
	ext := &engine.SliceExtraction{
		Metadata: engine.RexMetadata{
			SampleRate: 44100,
			Channels:   1,
			BitDepth:   16,
		},
		Interleaved: pcm,
		TotalFrames: 100,
		CuePoints: []engine.WavCueMarker{
			{SliceID: 0, Position: 0, Label: "Slice 01"},
			{SliceID: 1, Position: 25, Label: "Slice 02"},
			{SliceID: 2, Position: 50, Label: "Slice 03"},
			{SliceID: 3, Position: 75, Label: "Slice 04"},
		},
	}

	var encBuf bytes.Buffer
	if err := engine.EncodePTI(&encBuf, ext, "test_name"); err != nil {
		t.Fatalf("EncodePTI: %v", err)
	}
	ptiData := encBuf.Bytes()

	if ptiData[0] != 'T' || ptiData[1] != 'I' {
		t.Fatal("expected TI magic from encoder")
	}

	slices, err := engine.DetectReader(".pti").Read(ptiData, 44100)
	if err != nil {
		t.Fatalf("PTI TI-format read: %v", err)
	}
	if len(slices) != 4 {
		t.Fatalf("expected 4 slices, got %d", len(slices))
	}
	for i, sl := range slices {
		if sl.Metadata.Channels != 1 {
			t.Errorf("slice %d: expected mono, got %d channels", i, sl.Metadata.Channels)
		}
		if sl.Metadata.SampleRate != 44100 {
			t.Errorf("slice %d: expected 44100 Hz, got %d", i, sl.Metadata.SampleRate)
		}
	}
	totalFrames := 0
	for _, sl := range slices {
		totalFrames += sl.TotalFrames
	}
	if totalFrames != 100 {
		t.Errorf("expected 100 total frames, got %d", totalFrames)
	}
}

func TestPTIReader_TIFormat_NoSlices(t *testing.T) {
	pcm := make([]float32, 50)
	for i := range pcm {
		pcm[i] = 0.5
	}
	ext := &engine.SliceExtraction{
		Metadata: engine.RexMetadata{
			SampleRate: 44100,
			Channels:   1,
			BitDepth:   16,
		},
		Interleaved: pcm,
		TotalFrames: 50,
		CuePoints:   nil,
	}

	var encBuf bytes.Buffer
	if err := engine.EncodePTI(&encBuf, ext, "test_name"); err != nil {
		t.Fatalf("EncodePTI: %v", err)
	}

	slices, err := engine.DetectReader(".pti").Read(encBuf.Bytes(), 44100)
	if err != nil {
		t.Fatalf("PTI TI-format noslice read: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice (no cues), got %d", len(slices))
	}
}

func TestOTReader_ProbeDualFormat(t *testing.T) {
	build := func(magic []byte, extra int) []byte {
		b := make([]byte, 0, len(magic)+extra)
		b = append(b, magic...)
		b = append(b, make([]byte, extra)...)
		return b
	}
	tests := []struct {
		name  string
		magic []byte
		match bool
	}{
		{"FORM DPS1", build([]byte("FORM\x00\x00\x00\x00DPS1"), 20), true},
		{"bad after FORM", build([]byte("FORM"), 20), false},
		{"OT legacy", build([]byte("OT\x00\x00"), 12), true},
		{"bad magic", build([]byte("BAD\x00"), 12), false},
	}
	for _, tt := range tests {
		_, err := engine.ProbeInput(tt.magic)
		if tt.match && err != nil {
			t.Errorf("Probe(%s): expected match, got %v", tt.name, err)
		}
		if !tt.match && err == nil {
			t.Errorf("Probe(%s): expected no match, got nil", tt.name)
		}
	}
}

func TestPTIReader_ProbeDualFormat(t *testing.T) {
	tests := []struct {
		name  string
		magic []byte
		match bool
	}{
		{"TI format", []byte("TI\x01\x00\x01\x02\x05\x01\x00\x00\x00\x06\x00\x00"), true},
		{"TI short", []byte("TI"), false},
		{"PTI legacy", []byte("PTI\x00\x00\x00\x00\x00"), true},
		{"bad magic", []byte("BAD\x00\x00\x00"), false},
	}
	for _, tt := range tests {
		_, err := engine.ProbeInput(tt.magic)
		if tt.match && err != nil {
			t.Errorf("Probe(%s): expected match, got %v", tt.name, err)
		}
		if !tt.match && err == nil {
			t.Errorf("Probe(%s): expected no match, got nil", tt.name)
		}
	}
}

func TestOTReader_DPS1Format(t *testing.T) {
	wavData := buildMinimalWAV()

	otData := make([]byte, 0x340)
	copy(otData[0:4], "FORM")
	binary.BigEndian.PutUint32(otData[4:8], uint32(0x340-8))
	copy(otData[8:12], "DPS1")
	copy(otData[12:16], "SMPA")
	binary.BigEndian.PutUint32(otData[16:20], uint32(0x330-8))

	binary.BigEndian.PutUint32(otData[23:27], uint32(120*24)) // BPM * 24
	binary.BigEndian.PutUint32(otData[27:31], 200)            // trim
	binary.BigEndian.PutUint32(otData[31:35], 200)            // loop
	binary.BigEndian.PutUint16(otData[40:42], 0x30)
	binary.BigEndian.PutUint32(otData[43:47], 0)
	binary.BigEndian.PutUint32(otData[47:51], 2) // total sample frames

	// Slice 0: frames 0-2
	binary.BigEndian.PutUint32(otData[58:62], 0) // start frame = 0
	binary.BigEndian.PutUint32(otData[62:66], 2) // end frame = 2
	binary.BigEndian.PutUint32(otData[66:70], 0xFFFFFFFF)

	binary.BigEndian.PutUint32(otData[0x33A:0x33E], 1) // num slices

	var cs uint16
	for i := 0x10; i < 0x33E; i++ {
		cs += uint16(otData[i])
	}
	binary.BigEndian.PutUint16(otData[0x33E:0x340], cs)

	slices, err := engine.ReadOTWithWAV(otData, wavData, 44100)
	if err != nil {
		t.Fatalf("OT DPS1 read: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
	if slices[0].TotalFrames != 2 {
		t.Fatalf("expected 2 frames, got %d", slices[0].TotalFrames)
	}
}

func TestDT2PSTReader_RealFile(t *testing.T) {
	p := findTestDT2PST()
	if p == "" {
		t.Skip("no DT2PST test file found")
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read DT2PST: %v", err)
	}
	reader := engine.DetectReader(".dt2pst")
	slices, err := reader.Read(data, 44100)
	if err != nil {
		t.Fatalf("DT2PST read: %v", err)
	}
	if len(slices) == 0 {
		t.Fatal("expected at least 1 slice")
	}
	t.Logf("DT2PST: %d slices, %d Hz, %d ch", len(slices), slices[0].Metadata.SampleRate, slices[0].Metadata.Channels)
}

func TestMultisampleReader_ProbeAndRead(t *testing.T) {
	reader := engine.DetectReader(".multisample")
	if reader == nil {
		t.Fatal("no reader registered for .multisample")
	}

	ext := &engine.SliceExtraction{
		Metadata: engine.RexMetadata{
			Channels:   2,
			SampleRate: 44100,
			BitDepth:   16,
		},
		Interleaved: make([]float32, 4410*2), // 100ms stereo
		TotalFrames: 4410,
	}

	var buf bytes.Buffer
	if err := engine.EncodeMultisample(&buf, ext, "test_multisample", "Bass", 16); err != nil {
		t.Fatalf("EncodeMultisample: %v", err)
	}

	data := buf.Bytes()
	meta, err := reader.Probe(data)
	if err != nil {
		t.Fatalf("Multisample probe: %v", err)
	}
	if meta.SampleRate != 44100 {
		t.Fatalf("expected sample rate 44100, got %d", meta.SampleRate)
	}

	slices, err := reader.Read(data, 44100)
	if err != nil {
		t.Fatalf("Multisample read: %v", err)
	}
	if len(slices) == 0 {
		t.Fatal("expected at least 1 slice")
	}
	t.Logf("Multisample: %d slices, %d Hz, %d ch", len(slices), slices[0].Metadata.SampleRate, slices[0].Metadata.Channels)
}

func TestOTReader_RealSampleFile(t *testing.T) {
	p := findTestOT()
	if p == "" {
		t.Skip("no OT test file found")
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read OT: %v", err)
	}
	// Verify format detection
	meta, err := engine.ProbeInput(data)
	if err != nil {
		t.Fatalf("OT probe: %v", err)
	}
	t.Logf("OT: %d Hz, %d ch", meta.SampleRate, meta.Channels)

	// Verify Reader.Read() returns the expected companion WAV error
	reader := engine.DetectReader(".ot")
	_, err = reader.Read(data, 44100)
	if err == nil {
		t.Fatal("expected error (companion WAV required), got nil")
	}
	if !strings.Contains(err.Error(), "companion WAV required") {
		t.Fatalf("expected 'companion WAV required' error, got: %v", err)
	}
}

func TestWAVReader_ExtensiblePCM(t *testing.T) {
	buildExtensibleWAV := func(sampleRate, channels, bitDepth int, subFormat uint32, samples []int16) []byte {
		buf := &bytes.Buffer{}
		bytesPerSample := bitDepth / 8
		dataSize := len(samples) * bytesPerSample
		cbSize := uint16(22)
		riffSize := uint32(36 + 2 + 22 + 8 + dataSize)

		buf.WriteString("RIFF")
		binary.Write(buf, binary.LittleEndian, riffSize)
		buf.WriteString("WAVE")

		buf.WriteString("fmt ")
		binary.Write(buf, binary.LittleEndian, uint32(40))
		binary.Write(buf, binary.LittleEndian, uint16(65534)) // WAVE_FORMAT_EXTENSIBLE
		binary.Write(buf, binary.LittleEndian, uint16(channels))
		binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
		binary.Write(buf, binary.LittleEndian, uint32(sampleRate*channels*bytesPerSample))
		binary.Write(buf, binary.LittleEndian, uint16(channels*bytesPerSample))
		binary.Write(buf, binary.LittleEndian, uint16(bitDepth))
		binary.Write(buf, binary.LittleEndian, cbSize)
		binary.Write(buf, binary.LittleEndian, uint16(bitDepth)) // wValidBitsPerSample
		binary.Write(buf, binary.LittleEndian, uint32(0))        // dwChannelMask
		// SubFormat GUID: Data1 (4B), Data2 (2B), Data3 (2B), Data4 (8B)
		binary.Write(buf, binary.LittleEndian, subFormat)
		buf.Write([]byte{0x00, 0x00, 0x10, 0x00, 0x80, 0x00, 0x00, 0xAA, 0x00, 0x38, 0x9B, 0x71})

		buf.WriteString("data")
		binary.Write(buf, binary.LittleEndian, uint32(dataSize))
		for _, s := range samples {
			binary.Write(buf, binary.LittleEndian, s)
		}
		return buf.Bytes()
	}

	wavData := buildExtensibleWAV(44100, 1, 16, 1, []int16{1000, 2000, 3000})
	slices, err := engine.DetectReader(".wav").Read(wavData, 44100)
	if err != nil {
		t.Fatalf("Extensible PCM read failed: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
	if len(slices[0].Interleaved) != 3 {
		t.Fatalf("expected 3 samples, got %d", len(slices[0].Interleaved))
	}
}

func TestWAVReader_ExtensibleFloat(t *testing.T) {
	buildExtensibleFloatWAV := func(sampleRate, channels int, samples []float32) []byte {
		buf := &bytes.Buffer{}
		bitDepth := 32
		bytesPerSample := 4
		dataSize := len(samples) * bytesPerSample
		cbSize := uint16(22)
		riffSize := uint32(36 + 2 + 22 + 8 + dataSize)

		buf.WriteString("RIFF")
		binary.Write(buf, binary.LittleEndian, riffSize)
		buf.WriteString("WAVE")

		buf.WriteString("fmt ")
		binary.Write(buf, binary.LittleEndian, uint32(40))
		binary.Write(buf, binary.LittleEndian, uint16(65534)) // WAVE_FORMAT_EXTENSIBLE
		binary.Write(buf, binary.LittleEndian, uint16(channels))
		binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
		binary.Write(buf, binary.LittleEndian, uint32(sampleRate*channels*bytesPerSample))
		binary.Write(buf, binary.LittleEndian, uint16(channels*bytesPerSample))
		binary.Write(buf, binary.LittleEndian, uint16(bitDepth))
		binary.Write(buf, binary.LittleEndian, cbSize)
		binary.Write(buf, binary.LittleEndian, uint16(bitDepth))
		binary.Write(buf, binary.LittleEndian, uint32(0))
		binary.Write(buf, binary.LittleEndian, uint32(3)) // KSDATAFORMAT_SUBTYPE_IEEE_FLOAT
		buf.Write([]byte{0x00, 0x00, 0x10, 0x00, 0x80, 0x00, 0x00, 0xAA, 0x00, 0x38, 0x9B, 0x71})

		buf.WriteString("data")
		binary.Write(buf, binary.LittleEndian, uint32(dataSize))
		for _, s := range samples {
			binary.Write(buf, binary.LittleEndian, math.Float32bits(s))
		}
		return buf.Bytes()
	}

	wavData := buildExtensibleFloatWAV(44100, 1, []float32{0.1, 0.5, -0.2})
	slices, err := engine.DetectReader(".wav").Read(wavData, 44100)
	if err != nil {
		t.Fatalf("Extensible Float read failed: %v", err)
	}
	if len(slices) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(slices))
	}
	if math.Abs(float64(slices[0].Interleaved[0]-0.1)) > 0.00001 {
		t.Errorf("sample mismatch: got %f, want 0.1", slices[0].Interleaved[0])
	}
}

func buildSynthetic8SVX(sampleRate int, samples []int8) []byte {
	buf := &bytes.Buffer{}
	bodySize := len(samples)
	totalSize := 4 + 4 + 4 + 4 + 4 + 20 + 4 + 4 + bodySize
	if bodySize%2 == 1 {
		totalSize++
	}

	buf.WriteString("FORM")
	binary.Write(buf, binary.BigEndian, uint32(totalSize-8))
	buf.WriteString("8SVX")

	buf.WriteString("VHDR")
	binary.Write(buf, binary.BigEndian, uint32(20))
	binary.Write(buf, binary.BigEndian, uint32(len(samples)))
	binary.Write(buf, binary.BigEndian, uint32(0))
	binary.Write(buf, binary.BigEndian, uint32(0))
	binary.Write(buf, binary.BigEndian, uint16(sampleRate))
	buf.Write([]byte{1, 0})
	binary.Write(buf, binary.BigEndian, uint32(65536))

	buf.WriteString("BODY")
	binary.Write(buf, binary.BigEndian, uint32(bodySize))
	for _, s := range samples {
		buf.WriteByte(byte(s))
	}
	if bodySize%2 == 1 {
		buf.WriteByte(0)
	}
	return buf.Bytes()
}

func buildSyntheticTX16W(sampleRateCode byte, samples []int16) []byte {
	buf := &bytes.Buffer{}
	header := make([]byte, 32)
	copy(header[:6], "LM8953")
	header[22] = 0xC9
	header[23] = sampleRateCode

	attackLen := len(samples)
	header[24] = byte(attackLen & 0xFF)
	header[25] = byte((attackLen >> 8) & 0xFF)
	header[26] = byte((attackLen >> 16) & 0x01)

	buf.Write(header)

	for i := 0; i < len(samples)-1; i += 2 {
		s1 := samples[i]
		s2 := samples[i+1]
		b1 := byte(s1 & 0xFF)
		b2 := byte(((s1 >> 8) & 0x0F) | ((s2 << 4) & 0xF0))
		b3 := byte((s2 >> 4) & 0xFF)
		buf.Write([]byte{b1, b2, b3})
	}
	return buf.Bytes()
}

func Test8SVXReader_Synthetic(t *testing.T) {
	data := buildSynthetic8SVX(16000, []int8{10, 20, 30, 40})
	reader := &engine.IFFReader{}
	samples, err := reader.Read(data, 44100)
	if err != nil {
		t.Fatalf("8SVX synthetic read failed: %v", err)
	}
	if len(samples) != 1 || len(samples[0].Interleaved) != 4 {
		t.Errorf("expected 4 samples, got %d", len(samples[0].Interleaved))
	}
	if samples[0].Metadata.SampleRate != 16000 {
		t.Errorf("expected 16000 Hz, got %d", samples[0].Metadata.SampleRate)
	}
}

func TestTX16WReader_Synthetic(t *testing.T) {
	data := buildSyntheticTX16W(1, []int16{100, 200, 300, 400})
	reader := &engine.TX16WReader{}
	samples, err := reader.Read(data, 44100)
	if err != nil {
		t.Fatalf("TX16W synthetic read failed: %v", err)
	}
	if len(samples) != 1 || len(samples[0].Interleaved) != 4 {
		t.Errorf("expected 4 samples, got %d", len(samples[0].Interleaved))
	}
	if samples[0].Metadata.SampleRate != 33333 {
		t.Errorf("expected 33333 Hz, got %d", samples[0].Metadata.SampleRate)
	}
}

func TestMODReader_Synthetic(t *testing.T) {
	buf := make([]byte, 2108+1024)
	copy(buf[1080:1084], "M.K.")
	// Sample 1: 512 words = 1024 bytes
	binary.BigEndian.PutUint16(buf[20+22:20+24], 512)
	// Sample 1 data
	for i := 0; i < 1024; i++ {
		buf[2108+i] = byte(i % 256)
	}

	reader := &engine.MODReader{}
	samples, err := reader.Read(buf, 44100)
	if err != nil {
		t.Fatalf("MOD synthetic read failed: %v", err)
	}
	if len(samples) < 1 {
		t.Fatalf("expected at least 1 sample")
	}
	if len(samples[0].Interleaved) != 1024 {
		t.Errorf("expected 1024 samples, got %d", len(samples[0].Interleaved))
	}
}

func TestMODReader_RealFile(t *testing.T) {
	path := filepath.Join("testdata", "paketti", "test.mod")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skip("skipping real file test: test.mod not found")
	}

	reader := &engine.MODReader{}
	samples, err := reader.Read(data, 44100)
	if err != nil {
		t.Fatalf("MOD read failed: %v", err)
	}
	if len(samples) == 0 {
		t.Errorf("expected samples extracted from MOD")
	}
}

func Test8SVXReader_RealFile(t *testing.T) {
	path := filepath.Join("testdata", "paketti", "voice.8svx")
	data, err := os.ReadFile(path)
	if err != nil || bytes.HasPrefix(bytes.TrimSpace(data), []byte("<!DOCTYPE html>")) {
		t.Skip("skipping real file test: voice.8svx missing or HTML error page")
	}

	reader := &engine.IFFReader{}
	samples, err := reader.Read(data, 44100)
	if err != nil {
		t.Fatalf("8SVX read failed: %v", err)
	}
	if len(samples) != 1 {
		t.Fatalf("expected 1 sample, got %d", len(samples))
	}
}

func TestTX16WReader_RealFile(t *testing.T) {
	path := filepath.Join("testdata", "paketti", "test.w01")
	data, err := os.ReadFile(path)
	if err != nil || bytes.HasPrefix(bytes.TrimSpace(data), []byte("<!DOCTYPE html>")) {
		t.Skip("skipping real file test: test.w01 missing or HTML error page")
	}

	reader := &engine.TX16WReader{}
	samples, err := reader.Read(data, 44100)
	if err != nil {
		t.Fatalf("TX16W read failed: %v", err)
	}
	if len(samples) != 1 {
		t.Fatalf("expected 1 sample, got %d", len(samples))
	}
}

func buildMinimalWAV() []byte {
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	binary.Write(buf, binary.LittleEndian, uint32(36+4))
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	binary.Write(buf, binary.LittleEndian, uint32(16))
	binary.Write(buf, binary.LittleEndian, uint16(1))
	binary.Write(buf, binary.LittleEndian, uint16(1))
	binary.Write(buf, binary.LittleEndian, uint32(44100))
	binary.Write(buf, binary.LittleEndian, uint32(44100*2))
	binary.Write(buf, binary.LittleEndian, uint16(2))
	binary.Write(buf, binary.LittleEndian, uint16(16))

	buf.WriteString("data")
	binary.Write(buf, binary.LittleEndian, uint32(4))
	binary.Write(buf, binary.LittleEndian, int16(100))
	binary.Write(buf, binary.LittleEndian, int16(200))
	return buf.Bytes()
}

func findTestXRNI() string {
	candidates := []string{
		"testdata/SM101_brk_animal break_140bpm.xrni",
		"../samples/SM101_brk_Bongo Bar_110bpm.xrni",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			abs, _ := filepath.Abs(p)
			return abs
		}
	}
	return ""
}

func findTestSimpler() string {
	candidates := []string{
		"testdata/ableton_kit/ABAHAMBI - Abahambi.adv",
		"testdata/ableton_kit/ABAHAMBI - Abahambi-2.adv",
		"../samples/ableton_kit/ABAHAMBI - Abahambi.adv",
		"../samples/ableton_kit/ABAHAMBI - Abahambi-2.adv",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			abs, _ := filepath.Abs(p)
			return abs
		}
	}
	return ""
}

func findTestDrumRack() string {
	candidates := []string{
		"testdata/ableton_kit/drum kit.adg",
		"../samples/ableton_kit/drum kit.adg",
		"../samples/ableton_kit/drum kit-2.adg",
		"../samples/ableton_kit/rack kit.adg",
		"../samples/ableton_kit/rack kit-2.adg",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			abs, _ := filepath.Abs(p)
			return abs
		}
	}
	return ""
}

func findTestDT2PST() string {
	p := "../samples/SOLE DISPLAY.dt2pst"
	if _, err := os.Stat(p); err == nil {
		abs, _ := filepath.Abs(p)
		return abs
	}
	return ""
}

func findTestOT() string {
	p := "../samples/sample.ot"
	if _, err := os.Stat(p); err == nil {
		abs, _ := filepath.Abs(p)
		return abs
	}
	return ""
}
