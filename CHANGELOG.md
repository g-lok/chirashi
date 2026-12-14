# Changelog

All notable changes to chirashi will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.10.0] - 2026-12-13

### Added

- **1010music blackbox slicer patches (`blackbox`)**: new encoder writes
  `UserPatches/Slicer/<name>/patch.xml` plus one shared
  `<name>.wav`. Slice boundaries are frame-accurate `<slice pos="..."/>`
  entries, sorted and capped at 128 with no-loss splitting. Audio is forced to
  48 kHz/24-bit PCM; mono and stereo are preserved and user sample flags cannot
  override the device spec. The patch uses the blackbox 2 firmware 3.x
  `slicertrack` layout and a UTF-8 BOM.
- **1010music blackbox reader**: parses modern blackbox 2
  (`slicertrack`/`samtrack`/`multisamtrack` with `saminst`/`samasst`) and legacy
  `Presets/<name>/preset.xml` flat-cell dialects (blackbox 1.x, tangerine,
  bitbox). Slicer pads become one slice per `<slice pos>`; one-shot and
  multisample pads become one slice each, trimmed by `samstart`/`samlen`.
  Backslash paths and uppercase `.WAV` resolve case-insensitively.
- **Content-based `.xml` reader dispatch**: `DetectReaderFor` probes each
  candidate reader, so Synthstrom Deluge kits and 1010music presets can share
  the `.xml` extension without ambiguity.
- **1010music Bento output (`bento`, `bento-kit`)**: Bento shares the blackbox
  2 `patch.xml` schema. `-f bento` writes a 128-slice
  `UserPatches/Slicer/<name>/patch.xml` plus one shared WAV. `-f bento-kit`
  writes a 16-pad `UserPatches/OneShots/<name>/patch.xml` (`samtrack`) plus
  per-pad WAVs. Folder names strip periods and cap at 18 characters to match
  Bento's patch browser, aliases such as `bentokit` canonicalise, and audio is
  forced to 48 kHz/24-bit PCM. Reader support sorts `samtrack` pads by
  `celldisppos` and accepts `granslicertrack` Shredder patches.

### Changed

- `internal/engine/reader_xpm.go` trim and case-insensitive lookup helpers were
  generalised (`trimExtraction`, `findFileCaseInsensitive`) for reuse by the
  blackbox reader.
- **Automated Homebrew/Scoop updates**: stable `v*` tags now run a
  `package-managers` job that downloads `CHECKSUMS.txt`, updates
  `g-lok/homebrew-tap` and `g-lok/scoop-bucket`, and pushes the bump. The job
  uses a fine-grained `PACKAGING_TOKEN` scoped to those two repositories and
  is skipped for prereleases. A release-time verification step checks the
  rewritten version and every archive hash, and CI runs updater unit tests.
  Setup is documented in `docs/release-process.md`.

### Validation

- Blackbox and Bento encoders and readers are at evidence level E1 (structural
  and round-trip tests; schema from `blackbook`, ConvertWithMoss, and
  `blablack/patch-press`). Real blackbox/Bento imports are still pending; see
  `docs/validation-status.md`.

## [1.9.0] - 2026-12-10

New formats (Tonverk drum sets, Ableton Move kits, Synthstrom Deluge kits,
MPC programs) are covered by structural and round-trip tests; hardware
validation is still pending. See `docs/validation-status.md` for evidence
levels.

### Added

- **Ableton Move drum kits (`.ablpresetbundle`)**: new encoder writes a ZIP
  with `Preset.ablpreset` (instrumentRack → drumRack → drumCell pads),
  `BundleInfo.json`, and one 44.1 kHz/16-bit WAV per pad. Pads map to MIDI
  notes 36..51, capped at 16 slices with no-loss splitting. The preset uses
  the schema 1.8.3 drumCell parameter block and sets per-pad
  `Voice_Envelope_Hold` from the slice duration.
- **`.ablpresetbundle` reader**: parses pad `sampleUri` references, loads the
  bundled WAVs, and sorts pads by `receivingNote`.
- **Synthstrom Deluge kits (`deluge`)**: new encoder writes
  `KITS/<kit>.XML` plus `SAMPLES/<kit>/sliceNN.wav`. Every `soundSources`
  entry becomes one pad, capped at 128 with no-loss splitting. Audio is forced
  to 44.1 kHz/16-bit PCM (mono or stereo). Each sound includes a
  `defaultParams` block so the firmware creates a ParamManager; pads use
  `osc1 type="sample"` with ONCE loop mode and an exact end position.
- **Deluge kit reader**: parses `.XML` kit files, resolves `fileName`
  references through the SD-card root, kit directory, and firmware alternate
  paths, and returns pads in `soundSources` order.
- **Akai MPC program reader (`.xpm`)**: parses both drum (`type="Drum"`) and
  keygroup (`type="Keygroup"`) XML, loads companion WAVs beside the program,
  and trims each active layer with `SampleStart`/`SampleEnd`. Names without an
  extension resolve case-insensitively to `.wav`/`.WAV`, so chop-based kits
  that store several pads in one WAV round-trip.
- **Sample provenance note**: `samples/README.md` records SHA-256 checksums
  and warns that fixture provenance/licensing is not fully verified.

### Fixed

- Release workflow now marks tags containing `-` as GitHub prereleases, so
  `vX.Y.Z-rcN` no longer publishes as a normal release.
- **Elektron multi-sample (`.el`) mapping**: sample slots now reference the one
  companion WAV with `trim-start`/`trim-end` (exclusive), matching Tonverk's
  single-file multi-sample mode. The old mapping referenced `slice_01.wav`,
  `slice_02.wav`, … which were never written.

### Documentation

- Added `docs/validation-status.md`, `docs/release-process.md`, and
  `docs/roadmap.md`.
- Corrected the input format matrix: `.xpm` is now documented as readable.

## [1.9.0-rc1] - 2026-12-06

Release candidate. Superseded by 1.9.0.

### Added

- **Elektron Tonverk drum sets (`.eldrum`)**: new encoder writes a
  `<kit>/<kit>.eldrum` TOML mapping plus per-slice WAVs at fixed pitches
  `60, 62, 64, 65, 67, 69, 71, 72`. Inputs with more than 8 slices are split
  into multiple kits; nothing is truncated.
- **`.eldrum` reader**: parses the mapping and loads companion WAVs relative to
  the mapping file, sorting zones by pitch.
- **Device slice limit table**: `deviceMaxSlices` now covers every output
  format, including aliases (`sp404mk2`, `nnxt`, `bw`, `simpler`, `txw`).
  Limits are canonicalised before dispatch so aliases cannot bypass them.
- **No-loss splitting guarantees**: runners split oversized input before
  encoding; encoders return errors instead of silently truncating.
- **Docs**: `docs/device-slice-limits.md` documents the full limit table and
  rules. README gained a Tonverk section and corrected XRNI/ADG/NN-XT limits.

### Changed

- **XRNI / ADG limits**: 92 slices (MIDI notes 36..127), down from a
  misleading 128.
- **NN-XT / Bitwig multisample limits**: 104 slices (MIDI notes 24..127).
- **Tonverk output spec**: 48 kHz, 24-bit, mono. `-s`, `-b`, and `-m` cannot
  override these hardware requirements.
- **Tonverk kit names**: sanitised and truncated to 16 characters.

### Fixed

- **WAV cue chunk alignment**: `EncodeWavContainer` now pads odd-sized 24-bit
  data chunks to a word boundary. Without the pad byte the following `cue `
  chunk was shifted by one byte, so cue markers disappeared when 24-bit audio
  had an odd frame count (common with Tonverk output).
- **Silent truncation removed** from PGM, SP-404, SXT, XPM, XRNI, XY, EL, OT,
  PTI, DT2, OP-1, ADG, and multisample encoders. Oversized direct encoder
  calls now fail with a clear error.

## [1.8.1] - 2026-12-06

### Fixed

- **Bit-exact REX2 PCM round-trip**: `Float32ToPCM` multiplied by `2^(n-1)-1`
  while `PCMToFloat32` divided by `2^(n-1)`, dropping 1 LSB on roughly half of
  all samples whenever audio was decoded from and re-encoded to REX2. Both
  directions now share a symmetric `2^(n-1)` scale, round to nearest, and clamp.
- **WAV writer scaling**: `EncodeWavContainer` now uses the same PCM helper for
  8/16/24-bit output, fixing 8-bit offset drift (`*127 + 128` gave 1..255) and
  truncation bias in 16/24-bit files.

### Added

- **Regression tests**: exhaustive PCM↔float round-trip checks
  (`internal/engine/rex2/types_test.go`), WAV writer bit-exactness tests, and a
  CLI test that decodes → re-encodes `.rx2` → decodes again and requires
  identical PCM at 16 and 24-bit.
- **`go install` support in docs**: README now documents
  `go install github.com/g-lok/chirashi@latest` as a first-class installation
  path (the project is pure Go with no CGo or SDK).
- **pkg.go.dev documentation**: added package doc comments (`doc.go`,
  `cmd/doc.go`, `internal/engine/doc.go`) so pkg.go.dev renders real package
  documentation and command synopses instead of "no documentation".

### Changed

- **mise tasks**: `build` emits `build/chirashi`, `build-release` reads the
  version from `cmd/root.go`, and new `lint`, `check`, `install` and `release`
  tasks use `jj` for tagging/pushing.
- **Docs**: corrected the long-stale "REX2 output disabled" notes in `AGENTS.md`,
  refreshed README installation and architecture sections, and removed the
  obsolete REX SDK initialization shim from the CLI.

## [1.8.0] - 2026-09-27

### Added

- **Diagnostic Mode (`--info`)**:
  - Performs a read-only inspection of input files, displaying format-specific metadata, audio properties, and tempo.
  - Lists hard-coded slice regions with exact start/end frames and formatted `HH:MM:SS:ms` timestamps.
  - Supports all 17+ input formats including REX2, WAV, AIFF, Ableton, Renoise, and Bitwig.
- **Dry Run Mode (`--dry-run`)**:
  - Simulates the entire conversion pipeline without writing files or creating directories.
  - Displays input diagnostic info along with the planned output transformation (channels, sample rate, bit depth, destination paths, and split ranges).
- **JSON Output (`--json`)**:
  - Optional flag to output diagnostic and dry-run reports in strict, machine-parseable JSON format.

## [1.7.1] - 2026-09-27

### Fixed

- **REX2 Cue Accuracy**: Switched REX2 loop rendering to use exact sample-frame offsets for cue markers, eliminating timing drift seen in previous versions.
- **Resampling Scaling**: Fixed a critical bug where resampling audio would leave cue markers at original sample positions. All formats now scale cue marker positions proportionally during sample rate conversion.
- **REX2 Slice Visibility**: Reverted REX2 slicing to respect manually set/locked markers in 'Strict' mode, filtering out internal candidate transients that were flooding the output.
- **Mono Metadata Persistence**: Corrected a bug where downmixing to mono only updated the channel count metadata for the first audio slice.
- **Linux REX2 Support**: Enabled and verified REX2 integration tests on Linux, ensuring full parity with macOS and Windows.

## [1.7.0] - 2026-09-15

### Added

- **Bitwig Studio Multisample Export & Import (`-f multisample` / `-f bw`)**:
  - Full read and write support for Bitwig Studio `.multisample` archives.
  - Implements the open specification (`bitwig/multisample`), embedding uncompressed PCM audio files and `multisample.xml` zone mappings into a ZIP container for direct audio streaming.
- **Roland SP-404 MKII Export (`-f sp404` / `-f sp404mk2`)**:
  - Generates SD-card ready `ROLAND/SP-404MK2/IMPORT/` directory structure.
  - Auto-resamples audio to 48,000 Hz 16-bit linear PCM and maps up to 160 pads across Banks A–J (`A01_` ... `J16_`).
- **Akai Legacy MPC Program Export & Import (`-f pgm`)**:
  - Read and write support for binary `.pgm` drum programs for MPC 1000, MPC 500, and MPC 2500.
  - Chromatically maps up to 64 pads across Banks A–D starting at MIDI Note 36 (C2).
- **Reason NN-XT Patch Export & Import (`-f sxt` / `-f nnxt`)**:
  - Read and write support for Propellerhead / Reason Studios NN-XT `.sxt` binary `FORM` patch files and companion WAV samples.

## [1.6.0] - 2026-09-15

### Added

- **Recursive Preservation by Default**: Recursive directory scanning (`-r` / `--recursive`) now automatically preserves relative directory structure in output folders by default.
- **`--flatten` Flag**: Added `--flatten` option to collapse nested subdirectories into a single flat output folder when recursing.
- **`--normalize-splits` Documentation**: Added missing `--normalize-splits` CLI flag to README documentation.

### Fixed

- **WAVE_FORMAT_EXTENSIBLE SubFormat GUID Offset**: Corrected GUID Data1 payload offset calculation in `reader_wav.go` from `pos+24` to `pos+32`, fixing decoding failures for extensible PCM and float WAV files.
- **Slice Limit Documentation**: Expanded `--slice-limit` (`-l`) documentation to clarify output file splitting and normalization behavior.

## [1.5.0] - 2026-09-11

### Added

- **Vintage Sampler Support**:
  - **Yamaha TX16W**: Read and write support for `.w01`..`.w32` and `.txw` formats (12-bit packed mono PCM).
  - **Amiga IFF 8SVX/16SV**: Read and write support for classic Amiga 8-bit and 16-bit mono formats.
  - **ProTracker MOD**: Added input reader for extracting 8-bit samples directly from tracker modules.
- **WAVE_FORMAT_EXTENSIBLE Support**: Full support for reading high-precision and multi-channel WAV files using the `65534` (`0xFFFE`) format tag.
- **IEEE Float Decoding**: Support for decoding 32-bit and 64-bit IEEE Float WAV files.
- **Improved WAV Parser**: Standardized WAV parsing across all reader modules (XRNI, OT, DT2PST, OP-XY).

### Fixed

- **XRNI WAV Compatibility**: Refactored XRNI reader to support all WAV subtypes (PCM, Float, Extensible) embedded in `.xrni` containers.
- **OT Companion WAV Support**: Enhanced Octatrack companion WAV detection to handle extensible and floating-point formats.

## [1.4.3] - 2026-08-17

### Fixed

- **Version Parity**: Synchronized hardcoded version strings and build flags to ensure `--version` correctly reports `v1.4.3`.

## [1.4.2] - 2026-08-17

### Fixed

- **REX2 Strict Slicing**: Defaulted REX2 decoding to 'Strict' mode, treating every marker in the SLCE table as a hard slice. This ensures parity with Ableton Simpler and hardware samplers (like M8) that ignore internal transient sensitivity.
- **OP-1 Category**: Corrected default folder name to `chirashi` (8 chars) to fit the 10-character hardware limit.
- **Dynamic Metadata**: Replaced remaining `REXConverter` branding artifacts with the actual source filename in PTI, OP-1, and EL encoders.

### Added

- **--rex-sensitivity flag**: Re-enables the 'smart' adaptive transient filtering based on analysis sensitivity for REX2 files.

## [1.4.1] - 2026-08-17

### Fixed

- **Category Default**: Changed default `--category` from `chirashi-sliced` to `chirashi` to comply with the 10-character limit of the OP-1 hardware filesystem.

## [1.4.0] - 2026-08-17

### Added

- **`--category` / `-c` flag**: Overrides the organizational folder name for hardware samplers that support grouping (currently OP-1). Defaults to `chirashi`.
- **Dynamic Metadata**: All instrument formats (PTI, OP-1, EL) now use the source filename for internal instrument names instead of legacy hardcoded "REXConverter" or "chirashi" strings.

### Fixed

- **Artifact Cleanup**: Removed hardcoded "SOLE DISPLAY" and "REXConverter" artifacts from several encoders.

## [1.3.1] - 2026-08-17

### Fixed

- **DT2 Encoder Metadata**: Removed a hardcoded "SOLE DISPLAY" name artifact from the Digitakt II binary preset template. The preset name is now correctly derived from the input filename.

## [1.3.0] - 2026-08-17

### Added

- **Robust Batch Processing**: The runner now reports specific filenames that fail to convert and continues processing the rest of the directory instead of aborting the entire batch.
- **HTML Imposter Detection**: The REX2 decoder now explicitly detects `<!DOCTYPE html>` headers, identifying failed/redirected downloads that were saved with audio extensions.

## [1.2.2] - 2026-08-13

### Fixed

- **Filename Sanitization**: Collapses multiple underscores and spaces in output filenames for cleaner results.

## [1.2.1] - 2026-08-13

### Fixed

- **Trailing Underscores**: Removed trailing underscores from output filenames when no slice splitting occurs.

## [1.2.0] - 2026-08-13

### Added

- **CLI Documentation**: Improved help text and directory scanning documentation.

## [1.1.0] - 2026-08-13

### Added

- **The Open Ecosystem Update**:
  - **SFZ Export**: High-fidelity mapping to companion WAV files.
  - **Decent Sampler Export**: Modern XML-based .dspreset output.
  - **Akai MPC XPM Export**: XML drum programs for MPC Live/One/X.
  - **Sample Rate Auto-Detection**: Uses source sample rate by default if `-s` is omitted.
  - **Batch Audio Input**: Full support for WAV, AIFF, and CAF files as batch sources.

## [1.0.0] - 2026-08-12

### Added

- **Bit-Perfect DWOP Encoder**: Reverse-engineered predictor symmetry and bitstream alignment for REX2 encoding.
- **REX2 Output Enabled**: Successfully re-enabled `.rx2` output with bit-parity verification against original SDK.

## [0.5.0] - 2026-06-26

### Added

- **Pure Go REX2 implementation**: Decodes and encodes REX/RX2/RCY entirely in Go
  with no external dependencies. The `internal/engine/rex2/` package implements:
  - IFF chunk parser (CAT REX2, HEAD, CREI, TRSH, SINF, GLOB, SLCE, SDAT)
  - DWOP compression decoder with per-channel predictor state and variable-length bit stuffing
  - DWOP compression encoder for producing valid REX2 files
  - Legacy PTI and OT format readers
  - REX1 detection (returns error, no write support yet)

- **`--bpm-prefix` flag**: Prepends detected BPM to output filename (e.g.,
  `128-SourceName.wav`). BPM resolved from: metadata (REX OriginalTempo/Tempo,
  CAF Apple Loop beat count) → filename patterns (`_NNNbpm` suffix, `NNN` numeric
  prefix) → `--tempo` override.

### Changed

- **Build system simplified**: No more Zig, CGo, or REX SDK. Single `CGO_ENABLED=0 go build`
  produces a working binary for all platforms.
- **Linux support complete**: REX/RX2/RCY input now works on Linux (was blocked
  by REX SDK unavailability).

### Fixed

- **GLOB chunk layout**: `reserved` field is 2 bytes (not 4), `silenceSelected`
  is 2 bytes (not 1). GLOB chunk now correctly 22 bytes to match original.
- **Tempo clamping**: REX format requires 20-450 BPM. Tempo is now clamped to
  this range in the encoder. Values below 20 BPM → 20 BPM; above 450 BPM → 450 BPM.
- **Progress message BPM fallback**: `Tempo` field now displayed when
  `OriginalTempo` is 0 (previously showed `0.0 BPM` for non-REX/CAF sources).

### Known Issues

- **REX2 encoder DWOP compression**: Produces valid IFF structure but ReCycle
  rejects roundtrip files. SDAT size differs from original by ~600 bytes.
  Internal decode→encode→decode passes PCM validation. **RX2 output is
  temporarily disabled** — use WAV output for now.

### Removed

- **REX SDK dependency**: Zig bindings, CGo wrapper, and framework/DLL loading
  code removed. No more GPG-encrypted SDK tarballs in CI.

## [0.4.0] - 2026-06-25

### Added

- **`--bpm-prefix` flag**: Prepends detected BPM to output filename (e.g.,
  `128-SourceName.wav`). BPM resolved from: metadata (REX SDK `OriginalTempo` /
  `Tempo`, CAF Apple Loop beat count) → filename patterns (`_NNNbpm` suffix,
  `NNN` numeric prefix) → `--tempo` override.

### Fixed

- **Progress message BPM fallback**: `Tempo` field now displayed when
  `OriginalTempo` is 0 (previously showed `0.0 BPM` for non-REX/CAF sources).

## [0.3.1] - 2026-06-24

### Fixed

- **OT bit depth**: `ForceOTSpec()` was incorrectly forced to 24-bit. Reverted —
  OT supports both 16 and 24-bit via user's FLEX FORMAT setting. Encoder now
  respects user-specified bit depth with floor clamp at 16 (8-bit → 16).
- **AIFF MARK chunk size mismatch**: `markSize` calculation used `"X"` (1 byte)
  as default empty-label but actual write used `"S%02d"` (3+ bytes). Chunk size
  underreported by 2 bytes per empty-label marker → IFF data corruption.
- **CAF encoder hardcoded 16-bit**: `writeCAFPCM()` always wrote int16 samples
  regardless of `bitDepth` parameter. Rewritten with switch for 8/16/24-bit.
- **AIFF encoder only 16-bit**: `default` case in bitDepth switch silently wrote
  zero-byte PCM for 8/24-bit input. Now falls back to 16-bit.
- **`outputBaseName` path truncation with `-o` + `-l`**: truncated full path
  including directory separators when `nameLimit` applied. Now uses
  `filepath.Base()` before truncation, preserving directory structure.

## [0.3.0] - 2026-06-23

### Added

- **CAF encoder+reader**: writes Apple CAF with `lpcm` PCM + Apple Loop metadata
  UUIDs (beat count, time sig, descriptors) + beat markers UUID for slice
  positions. Reader reconstructs slices from beat markers. Self-registers via
  `init()`.
- **PTI reader dual-format**: dispatches on magic — `TI\x01` (encoder format,
  392-byte header, ratio table uint16 LE → frame pos) and `PTI\x00` (legacy
  format). `Probe()` accepts both.
- **OT reader dual-format**: dispatches on magic — `FORM...DPS1` (encoder
  format, IFF structure, 64×12-byte slice slots at offset 58, checksum at
  0x33E) and `OT\x00\x00` (legacy format). `Probe()` accepts both.
- **D2PST reader**: rewritten from stub to parse preset binary payload
  (`0x00 0x22 <uint32 LE pos> 0x00 0x08` patterns). No more non-existent .tlv
  file dependency.
- **samples/** directory with real-world test files: XRNI, D2PST, ADV/ADG
  drum rack kits, OT sample.ot
- Test helpers fallback to `samples/` when `testdata/` missing.
- All missing reader tests: D2PST roundtrip, XY roundtrip, OP-1 basic, EL
  basic, PTI basic, OT basic, CAF minimal reader, OT reader (ReadOTWithWAV),
  PTI TI-format roundtrip (4 slices + no-slice fallback), OT DPS1 roundtrip,
  OT/PTI Probe dual-format acceptance, DeviceMaxSlices PTI=48 verification.
- `simpler` format flag aliased to `adv` (was silently writing WAV).

### Changed

- **README.md rewritten**: TOC, accurate format details per row (Pascal
  strings, 80-bit float sample rate, 48-slice PTI limit, Apple Loop UUID docs),
  architecture diagram lists all 11 readers + 12 encoders, build/dev at bottom.
- **PTI device limit**: `deviceMaxSlices["pti"]` set to 48; runner auto-splits
  via `groupSlices()` when exceeded.
- AIFF MARK chunk uses Pascal strings (1-byte length prefix) per IFF spec.
- AIFF 80-bit extended float uses `ldexp(mantissa, exponent-16383-63)`.
- EL encoder uses `errWriter` wrapper for write error propagation.
- Full format audit: all 10 readers + 12 encoders verified for sample+slice
  correctness.

### Fixed

- **AIFF MARK corruption**: was writing null-terminated C strings + wrong
  `markSize` (`2 + numMarkers*8 + numMarkers*2`) → Pascal strings + correct
  formula `2 + sum((7 + len(name) + pad))`.
- **AIFF sample rate corruption**: used `rateBits + rateFrac/2^64` (16398 for
  44100) → `ldexp(mantissa, exponent-16383-63)` produces correct 44100.
- **AIFF sample rate in XRNI reader**: same extended float bug
  (`reader_xrni.go`).
- **Simpler SlicingRegions**: `len(slices)` → `2` (start+end per part).
- **EL encoder**: silent `fmt.Fprintf` error discard → `errWriter` propagates.
- **D2PST extension mismatch**: writer was `.dt2pst` but runner/reader used `.d2pst`
  (typo). Fixed to `.dt2pst` everywhere.
- **OT encoder**: disable 16-bit optimization (`BitDepth=16` sets `BitDepth=24`
  internally) to match OT hardware expectations.

## [0.1.0] - 2026-06-22

### Added

- Initial chirashi release (rebranded from rexconverter)
- REX/RX2/RCY input via Reason REX SDK v1.9.2
- Output formats: WAV, AIFF, PTI (Polyend Tracker), OT (Octatrack), OP-1 AIFF,
  OP-XY preset, Elektron multi-sample, DT2 (Digitakt II), XRNI (Renoise),
  Simpler, ADV/ADG/ALS (Ableton)
- Input formats: REX/RX2/RCY (via SDK), XRNI, ADV, ADG, AIFF, PTI, Simpler, Drum Rack
- Mono downmix with mode selection (sum, left, right, difference, dual-detect)
- Resampling (any rate 11kHz – 1MHz)
- Slice limiting + balanced splits for multi-file output
- BPM override
- GPG-encrypted REX SDK distribution via GitHub Actions

### Changed

- Package renamed `rexengine` → `engine`
- Binary renamed `rexconverter` → `chirashi`
- Build pipeline uses `b.createModule()` with manual Zig bindings instead of
  `zig translate-c` (which hangs on REX.h in 0.16.0)
- Test step uses `CGO_ENABLED=0` to avoid linking CGo symbols in test mode

### Fixed

- `-o` flag now uses the output path as-is in single-file mode
- `-o` + `-l` produces chunked output with `_01`, `_02` suffixes
- PTI encoder handles empty CuePoints (`--no-slices`) without panic
- OT checksum range corrected to `0x10:0x33E` (excludes checksum slot)
