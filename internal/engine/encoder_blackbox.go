package engine

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// 1010music blackbox constants. The writer targets blackbox 2 firmware 3.x
// slicer patches, which store one WAV plus frame-accurate slice positions:
//
//	UserPatches/Slicer/<name>/patch.xml
//	UserPatches/Slicer/<name>/<name>.wav
//
// The device accepts 16/24-bit PCM at 44.1/48 kHz. chirashi forces 48 kHz/24-bit
// for predictable playback, matching the device's own recording format.
const (
	blackboxMaxSlices  = 128
	blackboxSampleRate = 48000
	blackboxBitDepth   = 24
	blackboxNameLimit  = 64

	// 1010music Bento shares the session version="1" patch.xml format with
	// blackbox 2. Hardware browser clips folder names past 18 characters and
	// truncates at the first '.' period; OneShots drum kits have 16 pads
	// (2 rows of 8, celldisppos 0..15).
	bentoMaxSlices  = blackboxMaxSlices
	bentoKitMaxPads = 16
	bentoNameLimit  = 18
)

// sanitizeBlackboxPatchName makes a name safe for a patch folder and WAV file.
func sanitizeBlackboxPatchName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "chirashi_patch"
	}
	return sanitizeName(name, blackboxNameLimit)
}

// sanitizeBentoPatchName makes a name safe for a Bento patch folder and WAV
// file. Confirmed on hardware: the Bento patch browser truncates folder names
// at the first '.' and clips rows past 18 characters. Periods are dropped
// rather than replaced so "01. Clean Kit" becomes "01 Clean Kit" instead of a
// misleading "01_Clean_Kit".
func sanitizeBentoPatchName(name string) string {
	return sanitizeBentoName(name, bentoNameLimit)
}

func sanitizeBentoName(name string, limit int) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "chirashi_patch"
	}

	// Drop periods (browser cuts the displayed name at the first one) and
	// neutralise path separators plus FAT/exFAT-illegal characters.
	var b strings.Builder
	for _, r := range name {
		switch r {
		case '.', '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	cleaned := strings.Join(strings.Fields(b.String()), " ")
	if cleaned == "" {
		return "chirashi_patch"
	}

	if limit > 0 {
		runes := []rune(cleaned)
		if len(runes) > limit {
			cleaned = strings.TrimSpace(string(runes[:limit]))
		}
	}
	if cleaned == "" {
		return "chirashi_patch"
	}
	return cleaned
}

// EncodeBlackboxPatch writes a blackbox 2 slicer patch:
//
//	<parentDir>/UserPatches/Slicer/<name>/patch.xml
//	<parentDir>/UserPatches/Slicer/<name>/<name>.wav
//
// The whole extraction is written as one WAV and the cue points become
// <slice pos="..."> entries in frames. The device supports up to
// blackboxMaxSlices slices per slicer pad; larger inputs must be split by the
// caller.
func EncodeBlackboxPatch(parentDir string, extraction *SliceExtraction, name string) error {
	return encode1010SlicerPatch(parentDir, extraction, sanitizeBlackboxPatchName(name), "blackbox")
}

// EncodeBentoPatch writes a 1010music Bento slicer patch:
//
//	<parentDir>/UserPatches/Slicer/<name>/patch.xml
//	<parentDir>/UserPatches/Slicer/<name>/<name>.wav
//
// Bento uses the same session version="1" slicertrack schema as blackbox 2,
// with folder names sanitized for Bento's 18-character, period-free patch
// browser row.
func EncodeBentoPatch(parentDir string, extraction *SliceExtraction, name string) error {
	return encode1010SlicerPatch(parentDir, extraction, sanitizeBentoPatchName(name), "bento")
}

func encode1010SlicerPatch(parentDir string, extraction *SliceExtraction, name, device string) error {
	if extraction == nil || len(extraction.Interleaved) == 0 {
		return fmt.Errorf("cannot encode %s preset: extraction data is empty", device)
	}
	if extraction.Metadata.Channels <= 0 {
		return fmt.Errorf("cannot encode %s preset: invalid channel count %d", device, extraction.Metadata.Channels)
	}

	positions := blackboxPatchSlicePositions(extraction)
	if len(positions) > blackboxMaxSlices {
		return fmt.Errorf("cannot encode %s preset: %d slices exceeds %s limit of %d",
			device, len(positions), device, blackboxMaxSlices)
	}

	totalFrames := extraction.TotalFrames
	if totalFrames <= 0 {
		totalFrames = len(extraction.Interleaved) / extraction.Metadata.Channels
	}

	patchDir := filepath.Join(parentDir, "UserPatches", "Slicer", name)
	if err := os.MkdirAll(patchDir, 0o755); err != nil {
		return fmt.Errorf("%s: create patch directory: %w", device, err)
	}

	wavName := name + ".wav"
	wavPath := filepath.Join(patchDir, wavName)
	f, err := os.Create(wavPath)
	if err != nil {
		return fmt.Errorf("%s: create sample: %w", device, err)
	}
	wav := *extraction
	wav.CuePoints = nil // slice map lives in patch.xml
	wav.Metadata.BitDepth = blackboxBitDepth
	if err := EncodeWavContainer(f, &wav, blackboxBitDepth); err != nil {
		f.Close()
		return fmt.Errorf("%s: encode sample: %w", device, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("%s: close sample: %w", device, err)
	}

	xmlText := buildBlackboxPatchXML(name, wavName, totalFrames, positions)
	patchPath := filepath.Join(patchDir, "patch.xml")
	if err := os.WriteFile(patchPath, []byte(xmlText), 0o644); err != nil {
		return fmt.Errorf("%s: write patch.xml: %w", device, err)
	}
	return nil
}

// EncodeBentoKit writes a 1010music Bento 16-pad OneShots drum kit:
//
//	<parentDir>/UserPatches/OneShots/<name>/patch.xml
//	<parentDir>/UserPatches/OneShots/<name>/slice01.wav ... sliceNN.wav
//
// Each cue-delimited slice becomes one <cell type="saminst"> +
// <cell type="samasst"> pair addressed by celldisppos 0..15 (2 rows of 8 pads).
// Inputs with more than bentoKitMaxPads (16) slices must be split by the caller.
func EncodeBentoKit(parentDir string, extraction *SliceExtraction, name string) error {
	if extraction == nil || len(extraction.Interleaved) == 0 {
		return fmt.Errorf("cannot encode bento kit: extraction data is empty")
	}
	if extraction.Metadata.Channels <= 0 {
		return fmt.Errorf("cannot encode bento kit: invalid channel count %d", extraction.Metadata.Channels)
	}

	slices := splitExtractionIntoSlices(extraction)
	if len(slices) == 0 {
		return fmt.Errorf("cannot encode bento kit: no slices found")
	}
	if len(slices) > bentoKitMaxPads {
		return fmt.Errorf("cannot encode bento kit: %d slices exceeds bento kit limit of %d",
			len(slices), bentoKitMaxPads)
	}

	name = sanitizeBentoPatchName(name)
	patchDir := filepath.Join(parentDir, "UserPatches", "OneShots", name)
	if err := os.MkdirAll(patchDir, 0o755); err != nil {
		return fmt.Errorf("bento-kit: create patch directory: %w", err)
	}

	wavNames := make([]string, len(slices))
	frameCounts := make([]int, len(slices))
	for i := range slices {
		fileName := fmt.Sprintf("slice%02d.wav", i+1)
		wavNames[i] = fileName

		slice := slices[i]
		frames := slice.TotalFrames
		if frames <= 0 && slice.Metadata.Channels > 0 {
			frames = len(slice.Interleaved) / slice.Metadata.Channels
		}
		if frames <= 0 {
			frames = 1
		}
		frameCounts[i] = frames
		slice.CuePoints = nil
		slice.Metadata.BitDepth = blackboxBitDepth

		f, err := os.Create(filepath.Join(patchDir, fileName))
		if err != nil {
			return fmt.Errorf("bento-kit: create sample %s: %w", fileName, err)
		}
		if err := EncodeWavContainer(f, &slice, blackboxBitDepth); err != nil {
			f.Close()
			return fmt.Errorf("bento-kit: encode sample %s: %w", fileName, err)
		}
		if err := f.Close(); err != nil {
			return fmt.Errorf("bento-kit: close sample %s: %w", fileName, err)
		}
	}

	xmlText := buildBentoKitPatchXML(wavNames, frameCounts)
	patchPath := filepath.Join(patchDir, "patch.xml")
	if err := os.WriteFile(patchPath, []byte(xmlText), 0o644); err != nil {
		return fmt.Errorf("bento-kit: write patch.xml: %w", err)
	}
	return nil
}

// blackboxPatchSlicePositions turns cue points into sorted frame positions and
// guarantees a slice at frame 0. With no cue points the whole file is one slice.
func blackboxPatchSlicePositions(extraction *SliceExtraction) []int {
	totalFrames := extraction.TotalFrames
	if totalFrames <= 0 && extraction.Metadata.Channels > 0 {
		totalFrames = len(extraction.Interleaved) / extraction.Metadata.Channels
	}

	seen := map[int]bool{}
	var positions []int
	for _, cue := range extraction.CuePoints {
		pos := int(cue.Position)
		if pos < 0 {
			continue
		}
		if totalFrames > 0 && pos >= totalFrames {
			continue
		}
		if seen[pos] {
			continue
		}
		seen[pos] = true
		positions = append(positions, pos)
	}

	sort.Ints(positions)
	if len(positions) == 0 || positions[0] != 0 {
		positions = append(positions, 0)
		sort.Ints(positions)
	}
	return positions
}

// buildBlackboxPatchXML mirrors the cell order the device itself saves:
// track params, sequence cell, slicer cell, then the sample asset with slices.
func buildBlackboxPatchXML(trackName, wavName string, frames int, positions []int) string {
	if frames <= 0 {
		frames = 1
	}

	var b strings.Builder
	b.WriteString("\xEF\xBB\xBF") // device-written patches carry a UTF-8 BOM
	b.WriteString(xml.Header)
	b.WriteString("<document>\n")
	b.WriteString("    <session version=\"1\">\n")
	b.WriteString("        <track type=\"slicertrack\">\n")

	b.WriteString("            ")
	blackboxWriteParams(&b, blackboxTrackParams(trackName))
	b.WriteByte('\n')

	b.WriteString("            <cell type=\"noteseq\">\n")
	b.WriteString("                ")
	blackboxWriteParams(&b, blackboxNoteSeqParams())
	b.WriteByte('\n')
	b.WriteString("                <sequence/>\n")
	b.WriteString("            </cell>\n")

	b.WriteString("            <cell type=\"slicer\">\n")
	b.WriteString("                ")
	blackboxWriteParams(&b, blackboxSlicerParams())
	b.WriteByte('\n')
	b.WriteString("            </cell>\n")

	b.WriteString("            <cell type=\"samasst\">\n")
	b.WriteString("                ")
	blackboxWriteParams(&b, blackboxSampleParams(wavName, frames))
	b.WriteByte('\n')
	b.WriteString("                <slices>\n")
	for _, pos := range positions {
		fmt.Fprintf(&b, "                    <slice pos=\"%d\"/>\n", pos)
	}
	b.WriteString("                </slices>\n")
	b.WriteString("            </cell>\n")

	b.WriteString("        </track>\n")
	b.WriteString("    </session>\n")
	b.WriteString("</document>\n")
	return b.String()
}

func blackboxTrackParams(trackName string) [][2]string {
	return [][2]string{
		{"selcellpos", "0"},
		{"celldisppos", "0"},
		{"cellname", trackName},
		{"selseqpos", "0"},
		{"seqplayenable", "1"},
		{"trkgain", "0"},
		{"trkpan", "0"},
		{"trkmute", "0"},
		{"trksolo", "0"},
		{"trkfx1send", "0"},
		{"trkfx2send", "0"},
		{"midiinport", "0"},
		{"midiinchan", "0"},
		{"cc1inport", "0"},
		{"cc1inchan", "0"},
		{"cc2inport", "0"},
		{"midioutport", "0"},
		{"midioutchan", "0"},
		{"padrowoffset", "0"},
		{"outputbus", "0"},
		{"uiPlayMode", "1"},
		{"uiKeyOffset", "36"},
	}
}

func blackboxNoteSeqParams() [][2]string {
	return [][2]string{
		{"cellname", "Seq 1"},
		{"notesteplen", "10"},
		{"notestepcount", "16"},
		{"notestepcountset", "1"},
		{"seqstepmode", "1"},
		{"celldisppos", "0"},
		{"quantsizeseq", "1"},
		{"uiseqknobmode", "2"},
	}
}

func blackboxSlicerParams() [][2]string {
	return [][2]string{
		{"gaindb", "0"},
		{"pitch", "0"},
		{"panpos", "0"},
		{"cellmode", "2"},
		{"samtrigtype", "0"},
		{"loopmode", "0"},
		{"envattack", "0"},
		{"envdecay", "0"},
		{"envsus", "1000"},
		{"envrel", "200"},
		{"velamount", "0"},
		{"outputbus", "0"},
		{"polymodeslice", "0"},
		{"chokegrp", "0"},
		{"dualfilcutoff", "0"},
		{"res", "500"},
		{"fx1send", "0"},
		{"fx2send", "0"},
		{"overdrive", "0"},
		{"lfowave", "0"},
		{"lforate", "100"},
		{"lfoamount", "1000"},
		{"lfokeytrig", "0"},
		{"lfobeatsync", "0"},
		{"lforatebeatsync", "0"},
		{"celldisppos", "0"},
		{"actslice", "1"},
		{"slicestepmode", "0"},
		{"slicerquantsize", "13"},
		{"beatcount", "0"},
		{"playthru", "0"},
		{"synctype", "6"},
		{"slicepadstart", "1"},
		{"slicersync", "0"},
		{"slicescroll", "0"},
	}
}

func blackboxSampleParams(wavName string, frames int) [][2]string {
	frameCount := fmt.Sprintf("%d", frames)
	return [][2]string{
		{"filename", wavName},
		{"rootnote", "0"},
		{"keyrangebottom", "0"},
		{"keyrangetop", "0"},
		{"velroot", "0"},
		{"velrangebottom", "0"},
		{"velrangetop", "0"},
		{"samstart", "0"},
		{"samlen", frameCount},
		{"loopstart", "0"},
		{"loopend", frameCount},
	}
}

// buildBentoKitPatchXML builds a 1010music Bento / blackbox 2 OneShots
// (samtrack) patch: track params, one saminst+samasst pair per populated pad
// (celldisppos 0..N-1), then the track note sequencer cell.
func buildBentoKitPatchXML(wavNames []string, frameCounts []int) string {
	var b strings.Builder
	b.WriteString("\xEF\xBB\xBF")
	b.WriteString(xml.Header)
	b.WriteString("<document>\n")
	b.WriteString("    <session version=\"1\">\n")
	b.WriteString("        <track type=\"samtrack\">\n")

	b.WriteString("            ")
	blackboxWriteParams(&b, bentoSamTrackParams("Track 1"))
	b.WriteByte('\n')

	for i, wavName := range wavNames {
		frames := 1
		if i < len(frameCounts) && frameCounts[i] > 0 {
			frames = frameCounts[i]
		}
		b.WriteString("            <cell type=\"saminst\">\n")
		b.WriteString("                ")
		blackboxWriteParams(&b, bentoSamInstParams(i))
		b.WriteByte('\n')
		b.WriteString("            </cell>\n")

		b.WriteString("            <cell type=\"samasst\">\n")
		b.WriteString("                ")
		blackboxWriteParams(&b, blackboxSampleParams(wavName, frames))
		b.WriteByte('\n')
		b.WriteString("                <slices/>\n")
		b.WriteString("            </cell>\n")
	}

	b.WriteString("            <cell type=\"noteseq\">\n")
	b.WriteString("                ")
	blackboxWriteParams(&b, bentoKitNoteSeqParams())
	b.WriteByte('\n')
	b.WriteString("                <sequence/>\n")
	b.WriteString("            </cell>\n")

	b.WriteString("        </track>\n")
	b.WriteString("    </session>\n")
	b.WriteString("</document>\n")
	return b.String()
}

func bentoSamTrackParams(trackName string) [][2]string {
	return [][2]string{
		{"selcellpos", "0"},
		{"celldisppos", "0"},
		{"cellname", trackName},
		{"selseqpos", "0"},
		{"out3gain", "0"},
		{"fx1send", "0"},
		{"fx2send", "0"},
		{"midiinport", "0"},
		{"midiinchan", "0"},
		{"cc1inport", "0"},
		{"cc1inchan", "0"},
		{"cc2inport", "0"},
		{"midioutport", "0"},
		{"midioutchan", "0"},
		{"padrowoffset", "0"},
	}
}

func bentoSamInstParams(cellDispPos int) [][2]string {
	return [][2]string{
		{"gaindb", "0"},
		{"pitch", "0"},
		{"panpos", "0"},
		{"cellmode", "0"},
		{"samtrigtype", "0"},
		{"loopmodes", "0"},
		{"reverse", "0"},
		{"envattack", "0"},
		{"envdecay", "0"},
		{"envsus", "1000"},
		{"envrel", "200"},
		{"velamount", "0"},
		{"outputbus", "0"},
		{"polymode", "0"},
		{"chokegrp", "0"},
		{"dualfilcutoff", "0"},
		{"res", "500"},
		{"fx1send", "0"},
		{"fx2send", "0"},
		{"overdrive", "0"},
		{"multisammode", "0"},
		{"interpqual", "0"},
		{"loopfadeamt", "0"},
		{"lfowave", "0"},
		{"lforate", "100"},
		{"lfoamount", "1000"},
		{"lfokeytrig", "0"},
		{"lfobeatsync", "0"},
		{"lforatebeatsync", "0"},
		{"legatomode", "0"},
		{"celldisppos", fmt.Sprintf("%d", cellDispPos)},
	}
}

func bentoKitNoteSeqParams() [][2]string {
	return [][2]string{
		{"cellname", ""},
		{"notesteplen", "10"},
		{"notestepcount", "16"},
		{"seqstepmode", "1"},
		{"selcellpos", "0"},
		{"seqplayenable", "1"},
		{"quantsizeseq", "0"},
	}
}

func blackboxWriteParams(b *strings.Builder, attrs [][2]string) {
	b.WriteString("<params")
	for _, attr := range attrs {
		b.WriteByte(' ')
		b.WriteString(attr[0])
		b.WriteString("=\"")
		b.WriteString(blackboxEscapeAttr(attr[1]))
		b.WriteByte('"')
	}
	b.WriteString("/>")
}

func blackboxEscapeAttr(value string) string {
	var buf bytes.Buffer
	if err := xml.EscapeText(&buf, []byte(value)); err != nil {
		return ""
	}
	return buf.String()
}
