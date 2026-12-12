# TODO

Planning docs:

- [docs/validation-status.md](docs/validation-status.md) — evidence level per
  format and how to validate without hardware
- [docs/release-process.md](docs/release-process.md) — RC and final release
  workflow with jj
- [docs/roadmap.md](docs/roadmap.md) — ranked next formats and deferred work

## Build / CI

- [x] Add Linux REX support via pure Go implementation (v0.5.0)
- [ ] Force-push history rewrite to remove build artifacts from commit `45c4f3b`
      (immutable, requires destructive force-push — coordinate if needed)

## Features

- [x] Add WAV reading for batch input (v1.1.0)
- [x] Add SFZ output format (v1.1.0)
- [x] Add Decent Sampler output format (v1.1.0)
- [x] Add Akai MPC XPM output format (v1.1.0)
- [x] Sample rate auto-detection from input file (v1.1.0)
- [x] Tonverk `.eldrum` output and reader (v1.9.0-rc1)
- [x] Ableton Move drum-kit output and reader (`.ablpresetbundle`, E1)
- [ ] Akai MPC Sample project output (blocked on real template)
- [x] Synthstrom Deluge kit output and reader (E1)
- [x] 1010music Blackbox slicer patch output and reader (E1)
- [x] 1010music Bento slicer patch and 16-pad OneShots kit output and reader
      (E1)
- [x] Fix `.el` writer companion WAV layout (single shared WAV + trim points)
- [x] Add read support for `.xpm` (drum + keygroup)
- [ ] Add EXS24 output format
- [ ] Multi-channel output (>2 channels)
- [ ] D2PST companion WAV lookup via manifest.xml (currently requires matching
      filename without extension — manifest.xml may specify a different WAV path)

## REX2 Encoder

- [x] Fix DWOP compression to match original SDK output (bit-perfect match confirmed)
- [x] Re-enable REX2 output
- [ ] Add REX1 write support

## Tooling

- [ ] `mise run graphify` task failing (needs Gemini API key for semantic extraction)
- [x] Add a `lint` task (`go vet`; golangci-lint optional)
- [x] Add a `release` task for cutting tags (`mise run release`, uses `jj`)

## Documentation

- [ ] Add USAGE.md with worked examples (separate from README)
- [ ] Add ARCHITECTURE.md explaining the Go codebase
- [ ] Add a TROUBLESHOOTING.md for common issues

## Testing

- [x] samples/ directory with real-world test files
      (XRNI, D2PST, ADV, ADG, OT, REX2)
- [x] Test helpers fallback to samples/ when testdata/ missing
- [ ] CI cache strategy for test data files
- [ ] Add fuzz tests for format parsers
- [ ] Performance benchmarks
- [ ] Add more real-world sample files as they become available

## In Scope for Future

- [ ] AIFF 80-bit float write support (for non-44100 sample rates, encoder writes
      44100 directly; correct extended float encoding would add complexity)
- [ ] CAF ALAC encoding (requires macOS afconvert or external encoder)
- [ ] OT companion WAV generation in reader (currently returns error requiring
      manual WAV extraction)
