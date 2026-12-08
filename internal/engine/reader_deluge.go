package engine

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DelugeReader reads Synthstrom Deluge kit presets (KITS/*.XML). A kit is a
// single XML document whose soundSources list maps pads to WAV files, usually
// under SAMPLES/. Companion WAVs cannot be resolved from a byte slice, so the
// runner uses ReadPath.
type DelugeReader struct{}

type delugeKitXML struct {
	XMLName      xml.Name               `xml:"kit"`
	SoundSources *delugeSoundSourcesXML `xml:"soundSources"`
}

type delugeSoundSourcesXML struct {
	Sounds []delugeSoundXML `xml:"sound"`
}

type delugeSoundXML struct {
	Name string       `xml:"name,attr"`
	Osc1 delugeOscXML `xml:"osc1"`
	Osc2 delugeOscXML `xml:"osc2"`
}

type delugeOscXML struct {
	Type     string `xml:"type,attr"`
	FileName string `xml:"fileName,attr"`
}

func (r *DelugeReader) SupportedExtensions() []string {
	return []string{".xml"}
}

func (r *DelugeReader) Inspect(data []byte) map[string]interface{} {
	details := make(map[string]interface{})
	doc, err := parseDelugeKit(data)
	if err != nil {
		return details
	}
	details["format"] = "Synthstrom Deluge kit"
	refs := delugeSampleReferences(doc)
	details["sounds"] = len(doc.SoundSources.Sounds)
	details["sample_references"] = len(refs)
	return details
}

func (r *DelugeReader) Probe(data []byte) (*RexMetadata, error) {
	doc, err := parseDelugeKit(data)
	if err != nil {
		return nil, err
	}
	refs := delugeSampleReferences(doc)
	if len(refs) == 0 {
		return nil, fmt.Errorf("deluge: kit references no sample WAVs")
	}
	return &RexMetadata{
		Channels:   1,
		SampleRate: delugeSampleRate,
		BitDepth:   delugeBitDepth,
	}, nil
}

// Read cannot resolve companion WAV files from a byte slice. The runner uses
// ReadPath for Deluge kits.
func (r *DelugeReader) Read(data []byte, targetSampleRate int) ([]SliceExtraction, error) {
	return nil, fmt.Errorf("deluge: kit requires companion WAV files; read by path")
}

// ReadPath parses a kit and loads each referenced WAV. Sounds are kept in
// soundSources order, which is the pad/drum order used by the firmware.
func (r *DelugeReader) ReadPath(path string, targetSampleRate int) ([]SliceExtraction, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("deluge: read kit: %w", err)
	}
	doc, err := parseDelugeKit(data)
	if err != nil {
		return nil, err
	}

	baseDir := filepath.Dir(path)
	kitName := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	slices := make([]SliceExtraction, 0, len(doc.SoundSources.Sounds))
	for _, sound := range doc.SoundSources.Sounds {
		ref := delugeSoundSampleRef(sound)
		if ref == "" {
			continue
		}

		wavData, err := readDelugeSample(baseDir, kitName, ref)
		if err != nil {
			return nil, fmt.Errorf("deluge: sample %q: %w", ref, err)
		}

		slice, err := decodeWAVAsSingleSlice(wavData)
		if err != nil {
			return nil, fmt.Errorf("deluge: decode sample %q: %w", ref, err)
		}
		if targetSampleRate > 0 && slice.Metadata.SampleRate != targetSampleRate {
			if err := ForceSampleRate(slice, targetSampleRate); err != nil {
				return nil, fmt.Errorf("deluge: resample sample %q: %w", ref, err)
			}
		}

		label := strings.TrimSpace(sound.Name)
		if label == "" {
			label = fmt.Sprintf("Slice %02d", len(slices)+1)
		}
		slice.CuePoints = []WavCueMarker{{
			SliceID:  len(slices),
			Position: 0,
			Label:    label,
		}}
		slices = append(slices, *slice)
	}

	if len(slices) == 0 {
		return nil, fmt.Errorf("deluge: kit references no loadable sample WAVs")
	}
	return slices, nil
}

func parseDelugeKit(data []byte) (*delugeKitXML, error) {
	var doc delugeKitXML
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("deluge: not a Deluge kit: %w", err)
	}
	if doc.SoundSources == nil {
		return nil, fmt.Errorf("deluge: not a Deluge kit: missing soundSources")
	}
	return &doc, nil
}

func delugeSoundSampleRef(sound delugeSoundXML) string {
	if strings.EqualFold(sound.Osc1.Type, "sample") && strings.TrimSpace(sound.Osc1.FileName) != "" {
		return strings.TrimSpace(sound.Osc1.FileName)
	}
	if strings.EqualFold(sound.Osc2.Type, "sample") && strings.TrimSpace(sound.Osc2.FileName) != "" {
		return strings.TrimSpace(sound.Osc2.FileName)
	}
	return ""
}

func delugeSampleReferences(doc *delugeKitXML) []string {
	var refs []string
	for _, sound := range doc.SoundSources.Sounds {
		if ref := delugeSoundSampleRef(sound); ref != "" {
			refs = append(refs, ref)
		}
	}
	return refs
}

// readDelugeSample resolves a sample reference the same way the firmware does:
// first the real SD-card path, then a bare filename inside KITS/<kitName>/, and
// finally the "flattened" alternate name produced by collect-media saves.
func readDelugeSample(kitDir, kitName, ref string) ([]byte, error) {
	candidates := delugeSampleCandidates(kitDir, kitName, ref)
	for _, candidate := range candidates {
		data, err := os.ReadFile(candidate)
		if err == nil {
			return data, nil
		}
	}
	return nil, os.ErrNotExist
}

func delugeSampleCandidates(kitDir, kitName, ref string) []string {
	ref = strings.TrimSpace(ref)
	var candidates []string
	seen := map[string]bool{}
	add := func(path string) {
		if path == "" {
			return
		}
		path = filepath.Clean(path)
		if !seen[path] {
			seen[path] = true
			candidates = append(candidates, path)
		}
	}

	if filepath.IsAbs(ref) {
		add(ref)
		return candidates
	}

	rel := filepath.FromSlash(ref)

	// Kit-relative path (works for kits stored next to their samples).
	add(filepath.Join(kitDir, rel))

	// SD-card root path. A kit normally lives in <root>/KITS/<name>.XML and
	// references samples as SAMPLES/<name>/sliceNN.wav.
	if strings.EqualFold(filepath.Base(kitDir), "KITS") {
		add(filepath.Join(filepath.Dir(kitDir), rel))
	}

	// Firmware alternate directory: <dirPath>/<kitName>/.
	alternateDir := kitDir
	if kitName != "" {
		alternateDir = filepath.Join(kitDir, kitName)
	}

	// Firmware alternate 1: bare filename inside the alternate directory.
	add(filepath.Join(alternateDir, filepath.Base(rel)))

	// Firmware alternate 2: path after "SAMPLES/" with slashes flattened.
	slashRef := strings.ReplaceAll(ref, "\\", "/")
	if len(slashRef) >= 8 && strings.EqualFold(slashRef[:8], "SAMPLES/") {
		flattened := strings.ReplaceAll(slashRef[8:], "/", "_")
		add(filepath.Join(alternateDir, filepath.FromSlash(flattened)))
	}

	return candidates
}

func init() {
	RegisterReader(&DelugeReader{})
}
