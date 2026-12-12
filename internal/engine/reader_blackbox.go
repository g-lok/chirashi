package engine

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// BlackboxReader reads 1010music blackbox / blackbox 2 / nanobox tangerine /
// bitbox presets. A preset is an XML file named preset.xml (legacy) or
// patch.xml (blackbox 2), located in Presets/<name>/ or
// UserPatches/<type>/<name>/ on the SD card.
//
// Two dialects are handled:
//   - legacy: <session version="1"> with flat <cell type="sample"> and
//     <cell type="asset"> entries (blackbox 1.x, tangerine, bitbox)
//   - modern: <session version="1"> with <track> elements containing
//     <cell type="saminst"> / <cell type="samasst"> pairs, as saved by
//     blackbox 2 firmware 3.x
//
// A slicer pad stores its slice boundaries as <slice pos="frame"/> inside a
// <samasst> cell. Those positions are converted to one extraction per slice.
type BlackboxReader struct{}

type blackboxDocumentXML struct {
	XMLName xml.Name            `xml:"document"`
	Session *blackboxSessionXML `xml:"session"`
}

type blackboxSessionXML struct {
	Version string             `xml:"version,attr"`
	Cells   []blackboxCellXML  `xml:"cell"`
	Tracks  []blackboxTrackXML `xml:"track"`
}

type blackboxTrackXML struct {
	Type   string             `xml:"type,attr"`
	Params *blackboxParamsXML `xml:"params"`
	Cells  []blackboxCellXML  `xml:"cell"`
}

type blackboxCellXML struct {
	Type     string             `xml:"type,attr"`
	FileName string             `xml:"filename,attr"`
	Row      int                `xml:"row,attr"`
	Column   int                `xml:"column,attr"`
	Params   *blackboxParamsXML `xml:"params"`
	Slices   *blackboxSlicesXML `xml:"slices"`
}

type blackboxParamsXML struct {
	CellName        string `xml:"cellname,attr"`
	CellDispPos     string `xml:"celldisppos,attr"`
	FileName        string `xml:"filename,attr"`
	MultiSampleMode string `xml:"multisammode,attr"`
	SampleStart     int    `xml:"samstart,attr"`
	SampleLength    int    `xml:"samlen,attr"`
	RootNote        int    `xml:"rootnote,attr"`
	KeyRangeBottom  int    `xml:"keyrangebottom,attr"`
	KeyRangeTop     int    `xml:"keyrangetop,attr"`
	VelocityRoot    int    `xml:"velroot,attr"`
	VelocityLow     int    `xml:"velrangebottom,attr"`
	VelocityHigh    int    `xml:"velrangetop,attr"`
}

type blackboxSlicesXML struct {
	Slices []blackboxSliceXML `xml:"slice"`
}

type blackboxSliceXML struct {
	Position int `xml:"pos,attr"`
}

// blackboxPad is one sample reference resolved from either dialect.
type blackboxPad struct {
	Ref        string
	Label      string
	Params     *blackboxParamsXML
	Slices     []int
	DispPos    int
	HasDispPos bool
}

func (r *BlackboxReader) SupportedExtensions() []string {
	return []string{".xml"}
}

func (r *BlackboxReader) Probe(data []byte) (*RexMetadata, error) {
	doc, err := parseBlackboxDocument(data)
	if err != nil {
		return nil, err
	}
	if len(blackboxPads(doc)) == 0 {
		return nil, fmt.Errorf("blackbox: preset references no samples")
	}
	return &RexMetadata{
		Channels:   2,
		SampleRate: blackboxSampleRate,
		BitDepth:   blackboxBitDepth,
	}, nil
}

func (r *BlackboxReader) Inspect(data []byte) map[string]interface{} {
	details := make(map[string]interface{})
	doc, err := parseBlackboxDocument(data)
	if err != nil {
		return details
	}

	details["format"] = "1010music Blackbox preset"
	if doc.Session.Version != "" {
		details["session_version"] = doc.Session.Version
	}
	details["tracks"] = len(doc.Session.Tracks)

	pads := blackboxPads(doc)
	details["pads"] = len(pads)
	details["preset_type"] = blackboxPresetType(doc, pads)

	seen := map[string]bool{}
	var refs []string
	for _, pad := range pads {
		if pad.Ref == "" || seen[pad.Ref] {
			continue
		}
		seen[pad.Ref] = true
		refs = append(refs, pad.Ref)
	}
	if len(refs) > 0 {
		details["sample_references"] = refs
	}
	return details
}

// Read cannot resolve companion WAV files from a byte slice. The runner uses
// ReadPath for 1010music presets.
func (r *BlackboxReader) Read(data []byte, targetSampleRate int) ([]SliceExtraction, error) {
	return nil, fmt.Errorf("blackbox: preset requires companion WAV files; read by path")
}

// ReadPath parses a preset and loads every referenced WAV. Slicer pads become
// one extraction per slice position; one-shot and multisample pads become one
// extraction per sample, optionally trimmed by samstart/samlen.
func (r *BlackboxReader) ReadPath(path string, targetSampleRate int) ([]SliceExtraction, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("blackbox: read preset: %w", err)
	}
	doc, err := parseBlackboxDocument(data)
	if err != nil {
		return nil, err
	}

	pads := blackboxPads(doc)
	if len(pads) == 0 {
		return nil, fmt.Errorf("blackbox: preset references no sample WAVs")
	}

	baseDir := filepath.Dir(path)
	slices := make([]SliceExtraction, 0, len(pads))
	for _, pad := range pads {
		wavData, err := readBlackboxSample(baseDir, pad.Ref)
		if err != nil {
			return nil, fmt.Errorf("blackbox: sample %q: %w", pad.Ref, err)
		}

		full, err := decodeWAVAsSingleSlice(wavData)
		if err != nil {
			return nil, fmt.Errorf("blackbox: decode sample %q: %w", pad.Ref, err)
		}

		if len(pad.Slices) > 0 {
			positions := blackboxSlicePositions(pad.Slices, full.TotalFrames)
			if len(positions) > blackboxMaxSlices {
				return nil, fmt.Errorf("blackbox: pad %q has %d slices, limit is %d",
					pad.Ref, len(positions), blackboxMaxSlices)
			}
			full.CuePoints = make([]WavCueMarker, len(positions))
			for i, pos := range positions {
				full.CuePoints[i] = WavCueMarker{
					SliceID:  i,
					Position: uint32(pos),
					Label:    fmt.Sprintf("Slice %02d", i+1),
				}
			}
			if targetSampleRate > 0 && full.Metadata.SampleRate != targetSampleRate {
				if err := ForceSampleRate(full, targetSampleRate); err != nil {
					return nil, fmt.Errorf("blackbox: resample sample %q: %w", pad.Ref, err)
				}
			}

			parts := splitExtractionIntoSlices(full)
			for i := range parts {
				parts[i].CuePoints[0].Label = fmt.Sprintf("Slice %02d", len(slices)+i+1)
			}
			slices = append(slices, parts...)
			continue
		}

		start, end := 0, 0
		if pad.Params != nil {
			start = pad.Params.SampleStart
			if pad.Params.SampleLength > 0 {
				end = start + pad.Params.SampleLength
			}
		}
		full = trimExtraction(full, start, end)

		if targetSampleRate > 0 && full.Metadata.SampleRate != targetSampleRate {
			if err := ForceSampleRate(full, targetSampleRate); err != nil {
				return nil, fmt.Errorf("blackbox: resample sample %q: %w", pad.Ref, err)
			}
		}

		label := pad.Label
		if label == "" {
			label = strings.TrimSuffix(filepath.Base(pad.Ref), filepath.Ext(pad.Ref))
		}
		if label == "" {
			label = fmt.Sprintf("Pad %02d", len(slices)+1)
		}
		full.CuePoints = []WavCueMarker{{
			SliceID:  len(slices),
			Position: 0,
			Label:    label,
		}}
		slices = append(slices, *full)
	}

	if len(slices) == 0 {
		return nil, fmt.Errorf("blackbox: preset references no loadable sample WAVs")
	}
	return slices, nil
}

func parseBlackboxDocument(data []byte) (*blackboxDocumentXML, error) {
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	var doc blackboxDocumentXML
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("blackbox: not a 1010music preset: %w", err)
	}
	if doc.Session == nil {
		return nil, fmt.Errorf("blackbox: not a 1010music preset: missing session")
	}
	if len(doc.Session.Cells) == 0 && len(doc.Session.Tracks) == 0 {
		return nil, fmt.Errorf("blackbox: preset contains no tracks or cells")
	}
	return &doc, nil
}

// blackboxPads resolves every sample reference. Legacy flat cells and modern
// track cells are both accepted, so a preset that mixes dialects still loads.
// For samtrack/looptrack pads, celldisppos from each preceding saminst/loopinst
// cell is used to restore pad-slot order (0..15) when the device saved cells in
// interleaved row order.
func blackboxPads(doc *blackboxDocumentXML) []blackboxPad {
	var pads []blackboxPad
	for _, cell := range doc.Session.Cells {
		if pad, ok := blackboxCellPad(cell, ""); ok {
			pads = append(pads, pad)
		}
	}
	for _, track := range doc.Session.Tracks {
		label := ""
		if track.Params != nil {
			label = strings.TrimSpace(track.Params.CellName)
		}
		var trackPads []blackboxPad
		pendingPos := 0
		hasPendingPos := false
		anyDispPos := false
		for _, cell := range track.Cells {
			cellType := strings.ToLower(strings.TrimSpace(cell.Type))
			if (cellType == "saminst" || cellType == "loopinst") && cell.Params != nil && cell.Params.CellDispPos != "" {
				if pos, err := strconv.Atoi(strings.TrimSpace(cell.Params.CellDispPos)); err == nil {
					pendingPos = pos
					hasPendingPos = true
				}
				continue
			}
			if pad, ok := blackboxCellPad(cell, label); ok {
				if hasPendingPos {
					pad.DispPos = pendingPos
					pad.HasDispPos = true
					anyDispPos = true
					hasPendingPos = false
				}
				trackPads = append(trackPads, pad)
			}
		}
		if len(trackPads) > 1 {
			for i := range trackPads {
				trackPads[i].Label = ""
			}
		}
		if anyDispPos && (strings.EqualFold(track.Type, "samtrack") || strings.EqualFold(track.Type, "looptrack")) {
			sort.SliceStable(trackPads, func(i, j int) bool {
				if trackPads[i].HasDispPos && trackPads[j].HasDispPos {
					return trackPads[i].DispPos < trackPads[j].DispPos
				}
				return trackPads[i].HasDispPos
			})
		}
		pads = append(pads, trackPads...)
	}
	return pads
}

// blackboxCellPad accepts a modern sample asset (samasst), a legacy flat asset,
// or a legacy sample slot that points directly at a WAV.
func blackboxCellPad(cell blackboxCellXML, label string) (blackboxPad, bool) {
	switch strings.ToLower(strings.TrimSpace(cell.Type)) {
	case "samasst":
		ref := blackboxCellSampleRef(cell)
		if ref == "" {
			return blackboxPad{}, false
		}
		return blackboxPad{
			Ref:    ref,
			Label:  label,
			Params: cell.Params,
			Slices: blackboxCellSlices(cell),
		}, true
	case "sample", "asset":
		return blackboxLegacyPad(cell, label)
	default:
		return blackboxPad{}, false
	}
}

// blackboxLegacyPad accepts the pre-blackbox-2 flat cells. Slot cells can point
// at a preset folder instead of a WAV; those are skipped.
func blackboxLegacyPad(cell blackboxCellXML, label string) (blackboxPad, bool) {
	ref := blackboxCellSampleRef(cell)
	if ref == "" || !strings.EqualFold(filepath.Ext(ref), ".wav") {
		return blackboxPad{}, false
	}
	return blackboxPad{
		Ref:    ref,
		Label:  label,
		Params: cell.Params,
		Slices: blackboxCellSlices(cell),
	}, true
}

func blackboxCellSampleRef(cell blackboxCellXML) string {
	ref := strings.TrimSpace(cell.FileName)
	if ref == "" && cell.Params != nil {
		ref = strings.TrimSpace(cell.Params.FileName)
	}
	return ref
}

func blackboxCellSlices(cell blackboxCellXML) []int {
	if cell.Slices == nil {
		return nil
	}
	positions := make([]int, 0, len(cell.Slices.Slices))
	for _, slice := range cell.Slices.Slices {
		positions = append(positions, slice.Position)
	}
	return positions
}

func blackboxPresetType(doc *blackboxDocumentXML, pads []blackboxPad) string {
	for _, pad := range pads {
		if len(pad.Slices) > 0 {
			return "slicer"
		}
	}
	for _, track := range doc.Session.Tracks {
		if strings.EqualFold(track.Type, "slicertrack") || strings.EqualFold(track.Type, "granslicertrack") {
			return "slicer"
		}
		if strings.EqualFold(track.Type, "multisamtrack") {
			return "multisample"
		}
		for _, cell := range track.Cells {
			if strings.EqualFold(cell.Type, "saminst") && cell.Params != nil &&
				cell.Params.MultiSampleMode == "1" {
				return "multisample"
			}
		}
	}
	return "one-shot"
}

// blackboxSlicePositions sorts and de-duplicates slice positions, clamps them
// into the audio, and guarantees a slice at frame 0 so the first region always
// covers the start of the file.
func blackboxSlicePositions(raw []int, totalFrames int) []int {
	if totalFrames <= 0 {
		return []int{0}
	}
	seen := map[int]bool{}
	positions := make([]int, 0, len(raw)+1)
	for _, pos := range raw {
		if pos < 0 {
			continue
		}
		if pos >= totalFrames {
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

func readBlackboxSample(baseDir, ref string) ([]byte, error) {
	for _, candidate := range blackboxSampleCandidates(baseDir, ref) {
		if data, err := os.ReadFile(candidate); err == nil {
			return data, nil
		}
	}

	// Case-sensitive filesystems (Linux) reject the uppercase .WAV convention.
	base := filepath.Base(strings.ReplaceAll(ref, "\\", "/"))
	if path := findFileCaseInsensitive(baseDir, base); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			return data, nil
		}
	}
	return nil, os.ErrNotExist
}

func blackboxSampleCandidates(baseDir, ref string) []string {
	ref = strings.TrimSpace(strings.ReplaceAll(ref, "\\", "/"))
	var out []string
	seen := map[string]bool{}
	add := func(path string) {
		if path == "" {
			return
		}
		path = filepath.Clean(path)
		if !seen[path] {
			seen[path] = true
			out = append(out, path)
		}
	}

	if filepath.IsAbs(ref) {
		add(ref)
		return out
	}

	rel := filepath.FromSlash(ref)
	base := filepath.Base(rel)

	// Preset-relative (the usual layout, samples next to patch.xml).
	add(filepath.Join(baseDir, rel))
	add(filepath.Join(baseDir, base))

	// SD-card-root-style references like "UserPatches\Slicer\Name\file.wav".
	// The preset can be dropped anywhere, so retry with the last components.
	parts := strings.Split(ref, "/")
	for i := 1; i < len(parts); i++ {
		add(filepath.Join(baseDir, filepath.FromSlash(strings.Join(parts[i:], "/"))))
	}

	// Presets/<name>/ and UserPatches/<type>/<name>/ sit two or three levels
	// below the card root; try the card root when the preset was copied out.
	add(filepath.Join(baseDir, "..", "..", rel))
	add(filepath.Join(baseDir, "..", "..", base))
	add(filepath.Join(baseDir, "..", "..", "..", rel))

	return out
}

func init() {
	RegisterReader(&BlackboxReader{})
}
