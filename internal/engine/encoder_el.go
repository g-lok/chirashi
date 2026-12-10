package engine

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

type errWriter struct {
	w   io.Writer
	err error
}

func (ew *errWriter) write(s string) {
	if ew.err != nil {
		return
	}
	_, ew.err = io.WriteString(ew.w, s)
}

func (ew *errWriter) writef(format string, args ...interface{}) {
	if ew.err != nil {
		return
	}
	_, ew.err = fmt.Fprintf(ew.w, format, args...)
}

// EncodeEL writes an Elektron multi-sample mapping document. The mapping uses
// single-file multi-sample mode: every sample slot references the same
// companion WAV and trims the relevant region with trim-start/trim-end. This
// keeps the mapping and audio in sync; the previous output referenced
// slice_01.wav, slice_02.wav, ... which were never written.
//
// trim-end is exclusive: a slot covering [start, end) writes trim-start=start
// and trim-end=end, matching Tonverk's own single-file exports.
func EncodeEL(w io.Writer, extraction *SliceExtraction, name, wavName string) error {
	if extraction == nil || len(extraction.Interleaved) == 0 {
		return fmt.Errorf("cannot encode EL: extraction data is empty")
	}

	if name == "" {
		name = "chirashi"
	}
	if wavName == "" {
		wavName = name + ".wav"
	}
	wavName = filepath.Base(wavName)

	numSlices := len(extraction.CuePoints)
	if numSlices == 0 {
		numSlices = 1
	}
	if numSlices > 64 {
		return fmt.Errorf("cannot encode EL: %d slices exceeds Elektron multi-sample limit of 64", numSlices)
	}

	totalFrames := extraction.TotalFrames
	if totalFrames <= 0 {
		channels := extraction.Metadata.Channels
		if channels < 1 {
			channels = 1
		}
		totalFrames = len(extraction.Interleaved) / channels
	}

	ew := &errWriter{w: w}
	ew.write("# ELEKTRON MULTI-SAMPLE MAPPING FORMAT\n")
	ew.write("version = 0\n")
	ew.writef("name = '%s'\n\n", elQuote(name))

	for i := 0; i < numSlices; i++ {
		pitch := 24 + i

		ew.write("[[key-zones]]\n")
		ew.writef("pitch = %d\n", pitch)
		ew.writef("key-center = %.1f\n\n", float64(pitch))

		ew.write("[[key-zones.velocity-layers]]\n")
		ew.write("velocity = 0.49411765\n")
		ew.write("strategy = 'Forward'\n\n")

		ew.write("[[key-zones.velocity-layers.sample-slots]]\n")
		ew.writef("sample = '%s'\n", elQuote(wavName))

		if len(extraction.CuePoints) > 0 {
			start := int(extraction.CuePoints[i].Position)
			end := totalFrames
			if i+1 < len(extraction.CuePoints) {
				end = int(extraction.CuePoints[i+1].Position)
			}
			if start < 0 {
				start = 0
			}
			if start > totalFrames {
				start = totalFrames
			}
			if end > totalFrames {
				end = totalFrames
			}
			if end <= start {
				end = start
			}
			if start > 0 {
				ew.writef("trim-start = %d\n", start)
			}
			if end > 0 {
				ew.writef("trim-end = %d\n", end)
			}
		}
		ew.write("\n")
	}

	return ew.err
}

func elQuote(s string) string {
	return strings.ReplaceAll(s, "'", "\\'")
}
