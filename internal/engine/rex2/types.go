package rex2

import "math"

const (
	kREXPPQ    = 15360
	kMaxSlices = 1024
)

type FileInfo struct {
	Channels      int
	SampleRate    int
	SliceCount    int
	Tempo         int // BPM * 1000
	OriginalTempo int
	PPQLength     int
	TimeSigNum    int
	TimeSigDen    int
	BitDepth      int
	TotalFrames   int
	LoopStart     int
	LoopEnd       int
	RexSensitivity int
}

type SliceInfo struct {
	PPQPos       int
	SampleStart  int
	SampleLength int
}

type CreatorInfo struct {
	Name      string
	Copyright string
	URL       string
	Email     string
	FreeText  string
}

func bitDepthCode(depth int) uint8 {
	switch depth {
	case 8:
		return 1
	case 16:
		return 3
	case 24:
		return 5
	case 32:
		return 7
	default:
		return 3
	}
}

func bitDepthFromCode(code uint8) int {
	switch code {
	case 1:
		return 8
	case 3:
		return 16
	case 5:
		return 24
	case 7:
		return 32
	default:
		return 16
	}
}

// pcmScale returns the normalization scale (2^(n-1)) and the representable
// signed integer range for a PCM bit depth.
func pcmScale(bitDepth int) (scale float64, min, max int64) {
	switch bitDepth {
	case 8:
		return 128, -128, 127
	case 24:
		return 8388608, -8388608, 8388607
	case 32:
		return 2147483648, -2147483648, 2147483647
	default: // 16
		return 32768, -32768, 32767
	}
}

// PCMToFloat32 converts a signed PCM sample to a normalized float32 in [-1, 1].
// The scale is 2^(bitDepth-1), matching the inverse used by Float32ToPCM, so
// that PCMToFloat32 followed by Float32ToPCM is lossless for 8/16/24-bit audio.
func PCMToFloat32(s int32, bitDepth int) float32 {
	scale, _, _ := pcmScale(bitDepth)
	return float32(float64(s) / scale)
}

// Float32ToPCM converts a normalized float32 to a signed PCM sample, rounding
// to the nearest integer and clamping to the representable range. It is the
// exact inverse of PCMToFloat32 for 8/16/24-bit audio.
func Float32ToPCM(s float32, bitDepth int) int32 {
	scale, minS, maxS := pcmScale(bitDepth)
	if math.IsNaN(float64(s)) {
		return 0
	}
	v := math.Round(float64(s) * scale)
	if v > float64(maxS) {
		return int32(maxS)
	}
	if v < float64(minS) {
		return int32(minS)
	}
	return int32(v)
}

func clampSample(v int64, bitDepth int) int32 {
	_, minS, maxS := pcmScale(bitDepth)
	if v > maxS {
		return int32(maxS)
	}
	if v < minS {
		return int32(minS)
	}
	return int32(v)
}
