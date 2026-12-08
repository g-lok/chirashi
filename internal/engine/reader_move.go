package engine

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
)

// MoveReader reads Ableton Move drum-kit bundles (.ablpresetbundle). A bundle
// is a ZIP containing Preset.ablpreset, BundleInfo.json, and one WAV per pad
// under Samples/. Pads are ordered by their MIDI receiving note (36..51).
type MoveReader struct{}

type movePadRef struct {
	note int
	uri  string
}

func (r *MoveReader) SupportedExtensions() []string {
	return []string{".ablpresetbundle"}
}

func (r *MoveReader) Probe(data []byte) (*RexMetadata, error) {
	_, preset, err := openMoveBundle(data)
	if err != nil {
		return nil, err
	}
	if !movePresetHasPads(preset) {
		return nil, fmt.Errorf("move: preset contains no drum pads")
	}
	return &RexMetadata{
		SampleRate: moveSampleRate,
		Channels:   2,
		BitDepth:   moveBitDepth,
	}, nil
}

func (r *MoveReader) Inspect(data []byte) map[string]interface{} {
	details := make(map[string]interface{})
	zr, preset, err := openMoveBundle(data)
	if err != nil {
		return details
	}
	details["preset_name"] = preset.Name
	details["kind"] = preset.Kind
	pads := collectMovePads(preset.Chains)
	details["pad_count"] = len(pads)
	var uris []string
	for _, pad := range pads {
		uris = append(uris, pad.uri)
	}
	if len(uris) > 0 {
		details["sample_references"] = uris
	}

	// Report the actual sample format of the first pad when it is readable.
	if len(pads) > 0 {
		files := moveZipFiles(zr)
		if f := findMoveSample(files, pads[0].uri); f != nil {
			if wavData, err := readZipFile(f); err == nil {
				if slices, err := decodeWAVAsSingleSlice(wavData); err == nil {
					details["audio_sample_rate"] = slices.Metadata.SampleRate
					details["audio_channels"] = slices.Metadata.Channels
					details["audio_bit_depth"] = slices.Metadata.BitDepth
				}
			}
		}
	}
	return details
}

func (r *MoveReader) Read(data []byte, _ int) ([]SliceExtraction, error) {
	zr, preset, err := openMoveBundle(data)
	if err != nil {
		return nil, err
	}

	pads := collectMovePads(preset.Chains)
	if len(pads) == 0 {
		return nil, fmt.Errorf("move: preset contains no drum pads")
	}
	sort.SliceStable(pads, func(i, j int) bool { return pads[i].note < pads[j].note })

	files := moveZipFiles(zr)
	slices := make([]SliceExtraction, 0, len(pads))
	for _, pad := range pads {
		f := findMoveSample(files, pad.uri)
		if f == nil {
			return nil, fmt.Errorf("move: sample %q not found in bundle", pad.uri)
		}
		wavData, err := readZipFile(f)
		if err != nil {
			return nil, fmt.Errorf("move: read sample %q: %w", pad.uri, err)
		}
		slice, err := decodeWAVAsSingleSlice(wavData)
		if err != nil {
			return nil, fmt.Errorf("move: decode sample %q: %w", pad.uri, err)
		}
		if preset.Name != "" {
			slice.Metadata.CreatorName = preset.Name
		}
		slice.CuePoints = []WavCueMarker{{
			SliceID:  len(slices),
			Position: 0,
			Label:    fmt.Sprintf("Slice %02d", len(slices)+1),
		}}
		slices = append(slices, *slice)
	}
	if len(slices) == 0 {
		return nil, fmt.Errorf("move: bundle contains no loadable samples")
	}
	return slices, nil
}

func openMoveBundle(data []byte) (*zip.Reader, *movePresetDoc, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, fmt.Errorf("move: invalid bundle zip: %w", err)
	}

	var presetFile *zip.File
	for _, f := range zr.File {
		base := strings.ToLower(filepath.Base(f.Name))
		if base == "preset.ablpreset" {
			presetFile = f
			break
		}
		if presetFile == nil && strings.HasSuffix(base, ".ablpreset") {
			presetFile = f
		}
	}
	if presetFile == nil {
		return nil, nil, fmt.Errorf("move: bundle has no Preset.ablpreset")
	}

	presetData, err := readZipFile(presetFile)
	if err != nil {
		return nil, nil, fmt.Errorf("move: read Preset.ablpreset: %w", err)
	}
	var preset movePresetDoc
	if err := json.Unmarshal(presetData, &preset); err != nil {
		return nil, nil, fmt.Errorf("move: parse Preset.ablpreset: %w", err)
	}
	return zr, &preset, nil
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func movePresetHasPads(preset *movePresetDoc) bool {
	return len(collectMovePads(preset.Chains)) > 0
}

// collectMovePads walks instrumentRack -> drumRack -> pad chains. It also
// accepts a plain drumRack root so hand-written presets still load.
func collectMovePads(chains []moveChain) []movePadRef {
	var pads []movePadRef
	for _, chain := range chains {
		recursed := false
		for _, device := range chain.Devices {
			if device.Kind == "drumRack" && len(device.Chains) > 0 {
				pads = append(pads, collectMovePads(device.Chains)...)
				recursed = true
			}
		}
		if recursed {
			continue
		}

		for _, device := range chain.Devices {
			if device.Kind != "drumCell" {
				continue
			}
			uri, _ := device.DeviceData["sampleUri"].(string)
			if uri == "" {
				continue
			}
			note := 0
			if chain.DrumZone != nil {
				note = chain.DrumZone.ReceivingNote
			}
			pads = append(pads, movePadRef{note: note, uri: uri})
			break
		}
	}
	return pads
}

func moveZipFiles(zr *zip.Reader) map[string]*zip.File {
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[normalizeMoveZipName(f.Name)] = f
	}
	return files
}

func normalizeMoveZipName(name string) string {
	name = filepath.ToSlash(strings.TrimSpace(name))
	name = strings.TrimPrefix(name, "./")
	return name
}

func findMoveSample(files map[string]*zip.File, uri string) *zip.File {
	key := normalizeMoveZipName(uri)
	if f := files[key]; f != nil {
		return f
	}

	base := strings.ToLower(filepath.Base(key))
	for name, f := range files {
		if strings.ToLower(filepath.Base(name)) == base {
			return f
		}
	}
	return nil
}

func init() {
	RegisterReader(&MoveReader{})
}
