package engine

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ELDrumReader reads Elektron Tonverk drum-set mapping files (.eldrum). The
// mapping is TOML, but only a small subset is needed, so chirashi uses a
// dependency-free parser rather than pulling in a TOML library.
type ELDrumReader struct{}

type eldrumMapping struct {
	Version int
	Name    string
	Zones   []eldrumZone
}

type eldrumZone struct {
	Pitch     int
	KeyCenter float64
	Samples   []string
}

func (r *ELDrumReader) SupportedExtensions() []string {
	return []string{".eldrum"}
}

func (r *ELDrumReader) Inspect(data []byte) map[string]interface{} {
	details := make(map[string]interface{})
	m, err := parseELDrumMapping(data)
	if err != nil {
		return details
	}
	details["version"] = m.Version
	details["name"] = m.Name
	details["key_zones"] = len(m.Zones)
	var refs []string
	for _, z := range m.Zones {
		refs = append(refs, z.Samples...)
	}
	if len(refs) > 0 {
		details["sample_references"] = refs
	}
	return details
}

func (r *ELDrumReader) Probe(data []byte) (*RexMetadata, error) {
	m, err := parseELDrumMapping(data)
	if err != nil {
		return nil, err
	}
	if len(m.Zones) == 0 {
		return nil, fmt.Errorf("eldrum: mapping contains no key-zones")
	}
	return &RexMetadata{
		Channels:   1,
		SampleRate: eldrumSampleRate,
		BitDepth:   eldrumBitDepth,
	}, nil
}

// Read cannot resolve companion WAV files from a byte slice. The runner uses
// ReadPath for .eldrum files.
func (r *ELDrumReader) Read(data []byte, targetSampleRate int) ([]SliceExtraction, error) {
	return nil, fmt.Errorf("eldrum: mapping requires companion WAV files; read by path")
}

// ReadPath parses a mapping file and loads each referenced WAV relative to the
// mapping's directory. Samples are sorted by pitch so re-encoding preserves the
// Tonverk slot order.
func (r *ELDrumReader) ReadPath(path string, targetSampleRate int) ([]SliceExtraction, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("eldrum: read mapping: %w", err)
	}
	m, err := parseELDrumMapping(data)
	if err != nil {
		return nil, err
	}
	if len(m.Zones) == 0 {
		return nil, fmt.Errorf("eldrum: mapping contains no key-zones")
	}

	sort.SliceStable(m.Zones, func(i, j int) bool {
		return m.Zones[i].Pitch < m.Zones[j].Pitch
	})

	baseDir := filepath.Dir(path)
	slices := make([]SliceExtraction, 0, len(m.Zones))
	for _, zone := range m.Zones {
		if len(zone.Samples) == 0 {
			continue
		}
		samplePath := zone.Samples[0]
		if !filepath.IsAbs(samplePath) {
			samplePath = filepath.Join(baseDir, samplePath)
		}
		wavData, err := os.ReadFile(samplePath)
		if err != nil {
			// Be forgiving about mappings that store a path with directories
			// but sit next to the WAV on the SD card.
			alt := filepath.Join(baseDir, filepath.Base(zone.Samples[0]))
			if alt != samplePath {
				if altData, altErr := os.ReadFile(alt); altErr == nil {
					wavData, err = altData, nil
				}
			}
		}
		if err != nil {
			return nil, fmt.Errorf("eldrum: sample %q not found: %w", zone.Samples[0], err)
		}

		slice, err := decodeWAVAsSingleSlice(wavData)
		if err != nil {
			return nil, fmt.Errorf("eldrum: decode sample %q: %w", zone.Samples[0], err)
		}
		if err := ForceELDrumSpec(slice); err != nil {
			return nil, fmt.Errorf("eldrum: prepare sample %q: %w", zone.Samples[0], err)
		}
		slice.CuePoints = []WavCueMarker{{
			SliceID:  len(slices),
			Position: 0,
			Label:    fmt.Sprintf("Slice %02d", len(slices)+1),
		}}
		slices = append(slices, *slice)
	}
	if len(slices) == 0 {
		return nil, fmt.Errorf("eldrum: mapping contains no loadable samples")
	}
	return slices, nil
}

// decodeWAVAsSingleSlice decodes a WAV as one sample. Any cue markers embedded
// in the WAV are ignored because each .eldrum slot maps one whole file.
func decodeWAVAsSingleSlice(data []byte) (*SliceExtraction, error) {
	parts, err := (&WAVReader{}).Read(data, 0)
	if err != nil {
		return nil, err
	}
	if len(parts) == 1 {
		part := parts[0]
		return &part, nil
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("no audio frames")
	}
	channels := parts[0].Metadata.Channels
	total := 0
	for _, p := range parts {
		total += p.TotalFrames
	}
	pcm := make([]float32, 0, total*channels)
	for _, p := range parts {
		pcm = append(pcm, p.Interleaved...)
	}
	return &SliceExtraction{
		Metadata:    parts[0].Metadata,
		CuePoints:   []WavCueMarker{{SliceID: 0, Position: 0, Label: "Slice 01"}},
		Interleaved: pcm,
		TotalFrames: total,
	}, nil
}

func parseELDrumMapping(data []byte) (*eldrumMapping, error) {
	m := &eldrumMapping{}
	var current *eldrumZone

	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(stripTOMLComment(scanner.Text()))
		if line == "" {
			continue
		}

		switch line {
		case "[[key-zones]]":
			m.Zones = append(m.Zones, eldrumZone{})
			current = &m.Zones[len(m.Zones)-1]
			continue
		case "[[key-zones.velocity-layers]]", "[[key-zones.velocity-layers.sample-slots]]":
			continue
		}

		if strings.HasPrefix(line, "[[") {
			// Unknown table: ignore until the next key-zone.
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		value := strings.TrimSpace(line[eq+1:])

		switch key {
		case "version":
			if n, err := strconv.Atoi(value); err == nil {
				m.Version = n
			}
		case "name":
			if s, ok := parseTOMLString(value); ok {
				m.Name = s
			}
		case "pitch":
			if current != nil {
				if n, err := strconv.Atoi(value); err == nil {
					current.Pitch = n
				}
			}
		case "key-center":
			if current != nil {
				if f, err := strconv.ParseFloat(value, 64); err == nil {
					current.KeyCenter = f
				}
			}
		case "sample":
			if current != nil {
				if s, ok := parseTOMLString(value); ok && s != "" {
					current.Samples = append(current.Samples, s)
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("eldrum: read mapping: %w", err)
	}

	// A mapping without the header marker is almost certainly not .eldrum.
	if m.Version == 0 && m.Name == "" && len(m.Zones) == 0 {
		return nil, fmt.Errorf("eldrum: not a Tonverk drum-set mapping")
	}
	return m, nil
}

// stripTOMLComment removes a # comment while respecting quoted strings.
func stripTOMLComment(line string) string {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '#':
			return line[:i]
		}
	}
	return line
}

func parseTOMLString(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if len(value) < 2 {
		return "", false
	}
	quote := value[0]
	if quote != '"' && quote != '\'' {
		return "", false
	}
	if value[len(value)-1] != quote {
		return "", false
	}
	body := value[1 : len(value)-1]
	if quote == '\'' {
		return body, true
	}
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		i++
		if i >= len(body) {
			break
		}
		switch body[i] {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case '"':
			b.WriteByte('"')
		case '\\':
			b.WriteByte('\\')
		default:
			b.WriteByte(body[i])
		}
	}
	return b.String(), true
}

func init() {
	RegisterReader(&ELDrumReader{})
}
