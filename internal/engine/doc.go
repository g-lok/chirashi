// Package engine implements the chirashi conversion pipeline: input readers,
// slice processing (resampling, mono downmix, splitting), and output encoders.
//
// Format support is split across reader_*.go and encoder_*.go files. REX, RX2
// and RCY parsing/encoding is provided by the pure Go subpackage
// github.com/g-lok/chirashi/internal/engine/rex2 and adapted to the engine's
// SliceExtraction model by bridge.go.
package engine
