package engine

import (
	"encoding/binary"
	"fmt"
	"io"

	"github.com/g-lok/chirashi/internal/engine/rex2"
)

// EncodeWavContainer writes a PCM WAV with fmt, data, and optional cue chunks.
// Chunk order: RIFF > WAVE > fmt > data > cue. No LIST/INFO metadata.
// Writes sequentially in one pass — no post-hoc seeking.
func EncodeWavContainer(w io.WriteSeeker, extraction *SliceExtraction, targetBitDepth int) error {
	if extraction == nil || len(extraction.Interleaved) == 0 {
		return fmt.Errorf("cannot encode WAV: extraction data is empty")
	}

	bitDepth := 16
	if extraction.Metadata.BitDepth > 0 {
		bitDepth = extraction.Metadata.BitDepth
	}
	if targetBitDepth > 0 {
		if targetBitDepth < bitDepth {
			if targetBitDepth == 8 || targetBitDepth == 16 || targetBitDepth == 24 {
				bitDepth = targetBitDepth
			} else {
				return fmt.Errorf("unsupported hardware PCM bit depth requested: %d", targetBitDepth)
			}
		}
	}

	numChannels := extraction.Metadata.Channels
	sampleRate := extraction.Metadata.SampleRate
	bytesPerSample := bitDepth / 8
	bytesPerFrame := numChannels * bytesPerSample
	numFrames := len(extraction.Interleaved) / numChannels
	dataSize := numFrames * bytesPerFrame

	numCuePoints := len(extraction.CuePoints)
	cueChunkDataSize := 4 + numCuePoints*24

	// RIFF chunks are word-aligned: an odd-sized data chunk needs one pad byte
	// before the next chunk header. Without it, readers (including chirashi's
	// own WAV cue parser) see a one-byte-shifted chunk ID.
	dataPad := 0
	if dataSize%2 == 1 {
		dataPad = 1
	}

	totalSize := 12 + 24 + 8 + dataSize + dataPad + 8 + cueChunkDataSize
	riffSize := uint32(totalSize - 8)

	w.Write([]byte("RIFF"))
	binary.Write(w, binary.LittleEndian, riffSize)
	w.Write([]byte("WAVE"))

	w.Write([]byte("fmt "))
	binary.Write(w, binary.LittleEndian, uint32(16))
	binary.Write(w, binary.LittleEndian, uint16(1)) // PCM
	binary.Write(w, binary.LittleEndian, uint16(numChannels))
	binary.Write(w, binary.LittleEndian, uint32(sampleRate))
	binary.Write(w, binary.LittleEndian, uint32(sampleRate*bytesPerFrame))
	binary.Write(w, binary.LittleEndian, uint16(bytesPerFrame))
	binary.Write(w, binary.LittleEndian, uint16(bitDepth))

	w.Write([]byte("data"))
	binary.Write(w, binary.LittleEndian, uint32(dataSize))

	switch bitDepth {
	case 8:
		for _, fSample := range extraction.Interleaved {
			// 8-bit WAV PCM is unsigned (0..255) centered at 128.
			pcm := rex2.Float32ToPCM(fSample, 8)
			if err := binary.Write(w, binary.LittleEndian, uint8(pcm+128)); err != nil {
				return err
			}
		}
	case 24:
		for _, fSample := range extraction.Interleaved {
			val := rex2.Float32ToPCM(fSample, 24)
			if _, err := w.Write([]byte{byte(val), byte(val >> 8), byte(val >> 16)}); err != nil {
				return err
			}
		}
	default:
		for _, fSample := range extraction.Interleaved {
			if err := binary.Write(w, binary.LittleEndian, int16(rex2.Float32ToPCM(fSample, 16))); err != nil {
				return err
			}
		}
	}

	if dataPad == 1 {
		if _, err := w.Write([]byte{0}); err != nil {
			return err
		}
	}

	if numCuePoints > 0 {
		w.Write([]byte("cue "))
		binary.Write(w, binary.LittleEndian, uint32(cueChunkDataSize))
		binary.Write(w, binary.LittleEndian, uint32(numCuePoints))
		for _, cp := range extraction.CuePoints {
			binary.Write(w, binary.LittleEndian, uint32(cp.SliceID+1)) // dwName: 1-based
			binary.Write(w, binary.LittleEndian, cp.Position)          // dwPosition: sample offset (M8: data-relative)
			w.Write([]byte("data"))                                    // fccChunk: always "data"
			binary.Write(w, binary.LittleEndian, uint32(0))            // dwChunkStart: 0 (M8 compatible)
			binary.Write(w, binary.LittleEndian, uint32(0))            // dwBlockStart: 0
			binary.Write(w, binary.LittleEndian, cp.Position)          // dwSampleOffset: frame index
		}
	}

	return nil
}
