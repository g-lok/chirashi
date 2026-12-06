// Command chirashi converts sliced instrument formats used by hardware
// samplers and DAWs, in both directions, using a pure Go implementation with
// no CGo, native SDKs, or external dependencies.
//
// # Installation
//
//	go install github.com/g-lok/chirashi@latest
//
// Prebuilt binaries, Homebrew and Scoop packages are also available from the
// project's GitHub releases page.
//
// # Usage
//
//	chirashi [INPUT_FILES...] [flags]
//
// Convert a Renoise XRNI to a Polyend Tracker instrument:
//
//	chirashi kit.xrni -f pti -o pt_kit.pti
//
// Convert a REX2 loop to a Dirtywave M8-ready WAV with cue markers:
//
//	chirashi loop.rx2 -s 44100 -b 16 -o loop.wav
//
// Inspect a file without writing anything:
//
//	chirashi loop.rx2 --info
//	chirashi loop.rx2 --dry-run --json
//
// # Supported formats
//
// Input: REX (.rex), REX2 (.rx2), RCY (.rcy), Renoise XRNI, Ableton
// Simpler/Drum Rack/Live Set, Polyend Tracker (.pti), Elektron Octatrack (.ot),
// OP-XY, Bitwig multisample, Akai XPM/PGM, Reason NN-XT, WAV, AIFF, CAF,
// Yamaha TX16W, Amiga 8SVX/16SV, and ProTracker MOD.
//
// Output: WAV with cue markers, AIFF/AIFF-C, OP-1 AIFF, CAF Apple Loops, XRNI,
// PTI, OT, OP-XY preset, Bitwig multisample, SP-404 MKII, SFZ, Decent Sampler,
// XPM, PGM, SXT, Elektron multi-sample, Digitakt II, TX16W, 8SVX/16SV, Ableton
// ADV/ALS/ADG, and REX2.
//
// The REX/RX2/RCY codec lives in github.com/g-lok/chirashi/internal/engine/rex2
// and produces bit-exact PCM round-trips.
package main
