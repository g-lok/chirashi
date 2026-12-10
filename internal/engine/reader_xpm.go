package engine

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// XPMReader reads Akai MPC programs (.xpm). XPM is plain XML that references
// companion WAV files, usually in the same directory. Both drum programs and
// keygroup programs are supported; each active instrument layer becomes one
// slice. SampleStart/SampleEnd trim the referenced WAV, which is how chop-based
// drum programs store several pads inside a single file.
type XPMReader struct{}

type xpmDocumentXML struct {
	XMLName xml.Name      `xml:"MPCVObject"`
	Version xpmVersionXML `xml:"Version"`
	Program xpmProgramXML `xml:"Program"`
}

type xpmVersionXML struct {
	FileVersion string `xml:"File_Version"`
	Application string `xml:"Application"`
	Platform    string `xml:"Platform"`
}

type xpmProgramXML struct {
	Type        string             `xml:"type,attr"`
	ProgramName string             `xml:"ProgramName"`
	Instruments []xpmInstrumentXML `xml:"Instruments>Instrument"`
}

type xpmInstrumentXML struct {
	Number   int           `xml:"number,attr"`
	LowNote  *int          `xml:"LowNote"`
	HighNote *int          `xml:"HighNote"`
	Layers   []xpmLayerXML `xml:"Layers>Layer"`
}

type xpmLayerXML struct {
	Number      int    `xml:"number,attr"`
	Active      string `xml:"Active"`
	SampleName  string `xml:"SampleName"`
	SampleFile  string `xml:"SampleFile"`
	SampleStart *int   `xml:"SampleStart"`
	SampleEnd   *int   `xml:"SampleEnd"`
	LoopStart   *int   `xml:"LoopStart"`
	LoopEnd     *int   `xml:"LoopEnd"`
	LoopMode    *int   `xml:"LoopMode"`
}

func (r *XPMReader) SupportedExtensions() []string {
	return []string{".xpm"}
}

func (r *XPMReader) Probe(data []byte) (*RexMetadata, error) {
	if _, err := parseXPM(data); err != nil {
		return nil, err
	}
	return &RexMetadata{Channels: 2, SampleRate: 44100, BitDepth: 16}, nil
}

func (r *XPMReader) Inspect(data []byte) map[string]interface{} {
	details := make(map[string]interface{})
	doc, err := parseXPM(data)
	if err != nil {
		return details
	}
	details["format"] = "Akai MPC program"
	details["program_type"] = doc.Program.Type
	if doc.Program.ProgramName != "" {
		details["program_name"] = doc.Program.ProgramName
	}
	if doc.Version.FileVersion != "" {
		details["file_version"] = doc.Version.FileVersion
	}
	details["instruments"] = len(doc.Program.Instruments)

	refs := xpmSampleReferences(doc)
	if len(refs) > 0 {
		details["sample_references"] = refs
	}
	return details
}

// Read cannot resolve companion WAV files from a byte slice. The runner uses
// ReadPath for MPC programs.
func (r *XPMReader) Read(data []byte, targetSampleRate int) ([]SliceExtraction, error) {
	return nil, fmt.Errorf("xpm: program requires companion WAV files; read by path")
}

// ReadPath parses a program and loads every active instrument layer. Layers are
// kept in document order, which is the pad order for drum programs.
func (r *XPMReader) ReadPath(path string, targetSampleRate int) ([]SliceExtraction, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("xpm: read program: %w", err)
	}
	doc, err := parseXPM(data)
	if err != nil {
		return nil, err
	}

	baseDir := filepath.Dir(path)
	slices := make([]SliceExtraction, 0, len(doc.Program.Instruments))
	for _, inst := range doc.Program.Instruments {
		for _, layer := range inst.Layers {
			if !xpmLayerActive(layer.Active) {
				continue
			}

			sampleName := strings.TrimSpace(layer.SampleName)
			sampleFile := strings.TrimSpace(layer.SampleFile)
			if sampleName == "" && sampleFile == "" {
				continue
			}

			wavData, err := readXPMSample(baseDir, sampleName, sampleFile)
			if err != nil {
				ref := sampleFile
				if ref == "" {
					ref = sampleName
				}
				return nil, fmt.Errorf("xpm: sample %q: %w", ref, err)
			}

			slice, err := decodeWAVAsSingleSlice(wavData)
			if err != nil {
				return nil, fmt.Errorf("xpm: decode sample %q: %w", sampleName, err)
			}

			start := xpmInt(layer.SampleStart)
			end := xpmInt(layer.SampleEnd)
			slice = trimXPMExtraction(slice, start, end)

			if targetSampleRate > 0 && slice.Metadata.SampleRate != targetSampleRate {
				if err := ForceSampleRate(slice, targetSampleRate); err != nil {
					return nil, fmt.Errorf("xpm: resample sample %q: %w", sampleName, err)
				}
			}

			label := fmt.Sprintf("Pad %02d", len(slices)+1)
			slice.CuePoints = []WavCueMarker{{
				SliceID:  len(slices),
				Position: 0,
				Label:    label,
			}}
			slices = append(slices, *slice)
		}
	}

	if len(slices) == 0 {
		return nil, fmt.Errorf("xpm: program references no loadable sample WAVs")
	}
	return slices, nil
}

func parseXPM(data []byte) (*xpmDocumentXML, error) {
	var doc xpmDocumentXML
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("xpm: not an MPC program: %w", err)
	}
	return &doc, nil
}

func xpmLayerActive(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "false", "0", "no", "off":
		return false
	default:
		return true
	}
}

func xpmInt(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

func xpmSampleReferences(doc *xpmDocumentXML) []string {
	seen := map[string]bool{}
	var refs []string
	for _, inst := range doc.Program.Instruments {
		for _, layer := range inst.Layers {
			ref := strings.TrimSpace(layer.SampleFile)
			if ref == "" {
				ref = strings.TrimSpace(layer.SampleName)
			}
			if ref == "" || seen[ref] {
				continue
			}
			seen[ref] = true
			refs = append(refs, ref)
		}
	}
	return refs
}

// trimXPMExtraction cuts [start, end) out of a decoded WAV. Zero or out-of-range
// values mean "use the whole file", matching MPC's SampleEnd=0 convention.
func trimXPMExtraction(ext *SliceExtraction, start, end int) *SliceExtraction {
	channels := ext.Metadata.Channels
	if channels < 1 {
		channels = 1
	}
	total := ext.TotalFrames
	if maxFrames := len(ext.Interleaved) / channels; total > maxFrames {
		total = maxFrames
	}

	if start < 0 {
		start = 0
	}
	if start > total {
		start = total
	}
	if end <= 0 || end > total {
		end = total
	}
	if end <= start {
		end = total
	}
	if start == 0 && end == total {
		return ext
	}

	pcm := make([]float32, (end-start)*channels)
	copy(pcm, ext.Interleaved[start*channels:end*channels])

	out := *ext
	out.Interleaved = pcm
	out.TotalFrames = end - start
	out.CuePoints = nil
	return &out
}

func readXPMSample(baseDir, sampleName, sampleFile string) ([]byte, error) {
	for _, candidate := range xpmSampleCandidates(baseDir, sampleName, sampleFile) {
		if data, err := os.ReadFile(candidate); err == nil {
			return data, nil
		}
	}

	// Case-sensitive filesystems (Linux) reject the uppercase .WAV convention.
	for _, raw := range []string{sampleFile, sampleName} {
		raw = strings.TrimSpace(raw)
		if raw == "" || filepath.IsAbs(raw) {
			continue
		}
		raw = filepath.FromSlash(raw)
		searchDir := baseDir
		if dir := filepath.Dir(raw); dir != "." {
			searchDir = filepath.Join(baseDir, dir)
		}
		if p := findXPMFileCaseInsensitive(searchDir, filepath.Base(raw)); p != "" {
			if data, err := os.ReadFile(p); err == nil {
				return data, nil
			}
		}
	}

	return nil, os.ErrNotExist
}

func xpmSampleCandidates(baseDir, sampleName, sampleFile string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(path string) {
		path = filepath.Clean(path)
		if !seen[path] {
			seen[path] = true
			out = append(out, path)
		}
	}

	for _, raw := range []string{sampleFile, sampleName} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		raw = filepath.FromSlash(raw)
		if filepath.IsAbs(raw) {
			add(raw)
			continue
		}

		names := []string{raw}
		if filepath.Base(raw) != raw {
			names = append(names, filepath.Base(raw))
		}
		for _, name := range names {
			path := filepath.Join(baseDir, name)
			if filepath.Ext(name) != "" {
				add(path)
				continue
			}
			for _, ext := range []string{".wav", ".WAV", ".Wav"} {
				add(path + ext)
			}
		}
	}

	return out
}

func findXPMFileCaseInsensitive(dir, base string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	baseNoExt := strings.TrimSuffix(base, filepath.Ext(base))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.EqualFold(name, base) {
			return filepath.Join(dir, name)
		}
		if filepath.Ext(name) != "" &&
			strings.EqualFold(strings.TrimSuffix(name, filepath.Ext(name)), baseNoExt) &&
			strings.EqualFold(filepath.Ext(name), ".wav") {
			return filepath.Join(dir, name)
		}
	}
	return ""
}

func init() {
	RegisterReader(&XPMReader{})
}
