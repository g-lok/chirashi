package engine

import (
	"fmt"
	"strings"
)

type InputReader interface {
	Probe(data []byte) (*RexMetadata, error)
	Read(data []byte, targetSampleRate int) ([]SliceExtraction, error)
	Inspect(data []byte) map[string]interface{}
	SupportedExtensions() []string
}

// PathReader is an optional interface for formats whose mapping file
// references companion files (currently .eldrum and 1010music presets). The
// runner prefers ReadPath when a reader implements it.
type PathReader interface {
	InputReader
	ReadPath(path string, targetSampleRate int) ([]SliceExtraction, error)
}

var readers []InputReader

func RegisterReader(r InputReader) {
	readers = append(readers, r)
}

func DetectReader(ext string) InputReader {
	ext = strings.ToLower(ext)
	for _, r := range readers {
		for _, e := range r.SupportedExtensions() {
			if ext == e {
				return r
			}
		}
	}
	return nil
}

// DetectReaderFor resolves a reader for ext. When several readers claim the
// same extension (.xml is used by both Deluge kits and 1010music presets), each
// candidate is probed against the file contents and the first successful probe
// wins. With a single candidate this is equivalent to DetectReader.
func DetectReaderFor(ext string, data []byte) InputReader {
	ext = strings.ToLower(ext)
	var candidates []InputReader
	for _, r := range readers {
		for _, e := range r.SupportedExtensions() {
			if ext == e {
				candidates = append(candidates, r)
				break
			}
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	if len(candidates) == 1 || len(data) == 0 {
		return candidates[0]
	}
	for _, r := range candidates {
		if _, err := r.Probe(data); err == nil {
			return r
		}
	}
	// No probe matched: let the first reader report the real parse error.
	return candidates[0]
}

func ProbeInput(data []byte) (*RexMetadata, error) {
	for _, r := range readers {
		meta, err := r.Probe(data)
		if err == nil && meta != nil {
			return meta, nil
		}
	}
	return nil, fmt.Errorf("unsupported format: could not probe input")
}

var sampleLibraryPath string

func SetLibraryPath(path string) {
	sampleLibraryPath = path
}
