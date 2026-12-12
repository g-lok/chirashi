# AGENTS.md — chirashi agent instructions

## Project overview

Pure Go CLI for converting sliced instrument formats. Parses/encodes REX/RX2/RCY in-process (no SDK, no CGo, no Zig).

- **Go**: cmd/, internal/engine/, internal/engine/rex2/, tests/
- **No Zig, no C, no CGo, no REX SDK**

REX2 pure Go implementation: `internal/engine/rex2/` — IFF parser, DWOP decoder/encoder, slice model, legacy PTI/OT fallback, REX1 detection.

## History / Why Pure Go

### REX SDK → Pure Go migration (v0.4.0)

**Why we abandoned the REX SDK:**
- **macOS Intel + Zig dynlb issue**: Zig 0.16.0's dynamic library binding (`dynlb`) crashed on macOS Intel when loading the REX framework via CGo. The crash happened deep in Zig's linker during module initialization — not fixable without upstream Zig changes.
- **v26 breaking change**: Zig 0.16.x broke the CGo calling convention in a way that affected `cgo(callback)` handling. The project was stuck on Zig 0.15.x which had different APIs.
- **macOS framework complexity**: Embedding the REX Shared Library.framework required rpath patching, framework bundling, and different handling per architecture (Apple Silicon vs Intel).
- **Windows DLL loader issues**: The REX.c dynamic loader had path resolution issues on Windows.
- **CI complexity**: Required GPG-encrypted tarballs of the SDK, GPG keys in secrets, and decryption steps in GitHub Actions.

**Solution**: Implemented REX2 format decoding/encoding entirely in Go:
- `rex2/reader.go`: IFF chunk parser, handles CAT REX2, HEAD, CREI, TRSH, SINF, GLOB, SLCE, SDAT
- `rex2/dwop.go`: DPCM decoder with predictor state per channel, variable-length bit stuffing
- `rex2/encoder.go`: Produces valid CAT REX2 files with DWOP compression
- `rex2/legacy.go`: PTI and OT legacy format readers (same SliceInfo output)

**v1.8.1: Bit-Exact PCM Round-Trip**
- **PCM Scaling Fix**: `Float32ToPCM` multiplied by `2^(n-1)-1` while `PCMToFloat32` divided by `2^(n-1)`, dropping 1 LSB on roughly half of all samples during REX2 re-encode. Both directions now share a symmetric `2^(n-1)` scale with rounding and clamping.
- **WAV Writer**: `EncodeWavContainer` routes 8/16/24-bit output through the same helper, fixing 8-bit offset drift and truncation.
- **Regression Tests**: exhaustive PCM↔float round-trip tests plus a CLI test that decodes, re-encodes and decodes a real `.rx2` and demands bit-identical PCM.
- **Docs**: REX2 output status corrected (was documented as disabled), `jj`-based release tooling, `go install` added to README.

**v1.8.0: Info & Dry Run Modes**
- **Read-Only Inspection**: Added `--info` to display format-specific metadata, audio properties, and hard-coded slice regions with `HH:MM:SS:ms` timestamps.
- **Pipeline Simulation**: Added `--dry-run` to visualize the complete transformation plan (resampling, downmixing, split targets) without writing to disk.
- **JSON Support**: Added `--json` for machine-parseable diagnostic output.

**v1.7.1: Cue Accuracy & REX2 Refinement**
- **Exact Positioning**: Switched REX2 loop rendering to use sample-frame offsets for cue markers, eliminating timing drift seen in previous versions.
- **Resampling Scaling**: Fixed a critical bug where resampling audio would leave cue markers at original sample positions.
- **Slicing Default**: Reverted REX2 slicing to respect manually set/locked markers in 'Strict' mode, filtering out internal candidate transients.

**v1.7.0: Reason NN-XT Support**
- Reason NN-XT (.sxt) encoder and reader.
- Akai Legacy MPC Program (.pgm) encoder and reader.
- Roland SP-404 MKII encoder and SD card import directory writer.
- Bitwig Studio .multisample reader and encoder.

**v1.3.0: Robust Batch Release**
- **Fault Tolerance**: Runner logs per-file errors to Stderr and continues batch jobs.
- **Header Guard**: Explicit `<!DOCTYPE html>` detection to catch failed web downloads.

**v1.1.0: The Open Ecosystem Update**
- SFZ Export: Plain WAV + .sfz sidecar mapping.
- Decent Sampler Export: Plain WAV + .dspreset sidecar mapping.
- Akai MPC XPM Export: Modern XML-based drum programs for MPC Live/One/X.
- Sample Rate Auto-Detection: Automatically uses source sample rate if not specified via -s.
- **WAV Input**: Full support for standard PCM, IEEE Float (audioFormat 3), and `WAVE_FORMAT_EXTENSIBLE` (audioFormat 65534). Supports 8/16/24/32-bit integer and 32/64-bit float.

### REX2 encoder fix details (v0.5.1)
- **Predictor residual inversion**: Corrected case 2-4 logic to sequentially subtract accumulated deltas, matching the decoder's symmetric addition.
- **Stereo DPCM**: Aligned L+Delta channel encoding to process channels sequentially while maintaining bit-alignment.
- **Word alignment**: Added 4-byte zero-padding to SDAT chunk payloads to match word-aligned DWOP streams.
- **Slice sorting**: Enforced mandatory sorting of SLCE chunks by sample start position per REX2 specification.

## Key constraints

### REX2 encoder (resolved, v1.0.0+)
- DWOP output is bit-perfect against the original SDK: byte-for-byte identical SDAT/SLCE layout.
- ReCycle validation passes. `.rx2` output is fully enabled (`-f rx2`, `internal/engine/encode_rex2.go`).
- Encoder/decoder symmetry invariants that MUST be preserved (see `.learnings/LEARNINGS.md`):
  - predictor residuals subtract accumulated deltas in decoder order (cases 1–4);
  - stereo is encoded as L then Delta with shared bit alignment;
  - SDAT payloads are zero-padded to a 32-bit word boundary;
  - SLCE slices are sorted by sample start.
- PCM↔float conversion must stay symmetric: `PCMToFloat32` divides by `2^(n-1)`, `Float32ToPCM` multiplies by the same scale, rounds, then clamps. Using `2^(n-1)-1` on one side silently drops 1 LSB on ~50% of samples (fixed in v1.8.1).

### REX2 decoder details
- `rex2/types.go`: FileInfo, SliceInfo, CreatorInfo, REX2File structs. PTR stubs (format uses 4-byte PTR/length, not 8-byte offset for SDAT chunks, which differ from many docs).
- `rex2/reader.go`: Decode reads CAT REX2 → iterates chunks. Handles HEAD (glob+slice metadata), CREI (creator name/copyright/url/email/free text), TRSH (transient sensitivity/decay/freeze), SINF (sample info), GLOB (BPM, grids), SLCE (slice boundaries+ppq), SDAT (DWOP compressed audio). Raw PCM validated via `MTHD` frame count vs actual decoded frames.
- `rex2/dwop.go`: DWOP decoder — DPCM with predictor state per channel (L + delta for stereo). Supports 8/16/24/32-bit. Bit stuffing: variable-length code per sample, states 0-4 determine encoding length.
- `rex2/encoder.go` (`rex2.Encode`): Produces CAT REX2 with HEAD, CREI, SINF, GLOB, SLCE, SDAT (DWOP). Stereo encodes as L + delta channel. Bit depth from FileInfo.BitDepth. Predictor state per channel.
- `rex2/legacy.go`: PTI (`TI\x01`/`PTI\x00`) and OT (`FORM...DPS1`/`OT\x00\x00`) readers for legacy ReCycle formats. Returns same SliceInfo slice.
- `bridge.go`: Adapter between rex2 package and engine. DecodeREX2 → SliceExtraction (PCM float32, cue markers, metadata). Tempo/OriginalTempo divided by 1000 (REX2 stores BPM*1000). CREI + TRSH mapped to RexMetadata. Pure Go, no CGo, no build tags.
- **Edge cases**: Single-slice files (no SLCE chunk). RCY has no tempo (REX2 has all zeros). 8-bit audio less common.
- **REX1 detection**: REX1 format uses `CAT REX\x01` (no SLCE, inline sample positions). rex2 package detects and returns error (no REX1 write support yet).

### CLI --bpm-prefix
- `--bpm-prefix` (bool): prepend detected BPM to output filename
- BPM resolution chain: metadata OriginalTempo → Tempo → filename `_NNNbpm`/`NNN` prefix → `--tempo` override
- `--tempo` conflict (>0.5 BPM diff from metadata) → use metadata, print warning
- `-o` without `-l`: skip prefix silently, print warning
- `-o` with `-l`: prefix applied to each chunk
- BPM formatted as integer or 1-decimal float, trailing `.0` stripped

### CLI -o semantics
- When `-o` is set WITHOUT `-l` (slice limit): use the path as-is, no sanitization, no suffix
- When `-o` is set WITH `-l`: treat the path as a base name pattern, append chunk suffixes (_01, _02, ...)
- `cmd/root.go` restricts `-o` to single-input mode

### Format-specific constraints
- **AIFF MARK**: Pascal strings (1-byte length prefix), padded to even boundary per IFF spec
- **AIFF MARK default label**: markSize calc and actual write MUST use same default (currently `fmt.Sprintf("S%02d", i+1)`). Using different defaults ("X" vs "S%02d") produces wrong chunk size → data corruption
- **AIFF sample rate**: 80-bit extended float with `ldexp(mantissa, exponent-16383-63)` formula
- **AIFF encoder**: only supports 16-bit PCM. default case falls back to 16-bit silently
- **CAF encoder**: `writeCAFPCM` now handles 8/16/24-bit via switch. `Force44100Spec` forces 16-bit before encoding, but if bitDepth differs, function respects it
- **CAF**: Linux uses `lpcm` PCM (no afconvert), metadata via standard UUID chunks
- **D2PST**: slice positions embedded in binary payload as `00 22 <uint32 LE pos> 00 08` patterns (no TLV file)
- **PTI readers**: dual-format dispatch — `TI\x01` (encoder, 280–375 ratio table) and `PTI\x00` (legacy)
- **OT readers**: dual-format dispatch — `FORM...DPS1` (encoder, IFF structure, checksum at 0x33E) and `OT\x00\x00` (legacy)
- **PTI limit**: hardware max 48 slices, runner auto-splits via groupSlices
- **OT bit depth**: encoder respects user bit depth. OT supports 16 and 24-bit (24-bit DAC/ADC, user selects FLEX FORMAT)
- **Scale factor**: WAV/OP-1/PTI use 32767.0; AIFF/CAF use 32768.0 (both correct per spec). REX2 PCM↔float uses symmetric `2^(n-1)` scaling (`rex2.PCMToFloat32`/`rex2.Float32ToPCM`) — do not reintroduce `2^(n-1)-1` on the encode side.
- **Simpler ADV**: SlicingRegions value is always 2 (start+end per part)
- **EncodeWavContainer**: only DOWNGRADES bit depth (when targetBitDepth < extraction.BitDepth). Never upgrades. To force higher bit depth, set extraction metadata + pass matching targetBitDepth (or 0 to skip check). Odd-sized data chunks (e.g. 24-bit mono with odd frames) MUST be padded with one zero byte before the `cue ` chunk; otherwise cue chunk IDs are shifted and markers are lost.
- **REX2 output (.rx2)**: ENABLED. `-f rx2` writes a valid CAT REX2 with bit-perfect DWOP audio; verified by `TestIntegration_REX2ReencodePCMExact` and the `rex2` unit roundtrip suite. REX1 write is still unsupported.
- **Tonverk `.eldrum`**: drum-set folder = `<kit>/<kit>.eldrum` + `01.wav`…`08.wav`. 8 pads at fixed pitches `60,62,64,65,67,69,71,72`; audio forced to 48 kHz/24-bit/mono (`ForceELDrumSpec`, user flags cannot override); kit names sanitised/truncated to 16 chars. Inputs >8 slices split into multiple kits, never truncated. `.eldrum` reader is path-based (`PathReader`), resolves companion WAVs, sorts zones by pitch, ignores unknown TOML keys. `.elmulti` is out of scope.
- **Ableton Move `.ablpresetbundle`**: ZIP with `Preset.ablpreset` (instrumentRack → drumRack → drumCell), `BundleInfo.json`, and `Samples/sliceNN.wav`. 16 pads at MIDI notes `36..51`; audio forced to 44.1 kHz/16-bit PCM (`ForceMoveSpec`, mono/stereo preserved, user flags cannot override). `Voice_Envelope_Hold` is per-pad slice duration + 0.1 s. Reader resolves `deviceData.sampleUri` inside the ZIP and sorts pads by `receivingNote`. Format aliases `ablpreset`/`ablpresetbundle` canonicalise to `move`. Evidence level E1; real Move import pending.
- **Synthstrom Deluge kit**: output is `<base>/KITS/<kit>.XML` + `<base>/SAMPLES/<kit>/sliceNN.wav`; sample refs written as `SAMPLES/<kit>/sliceNN.wav`. 128 pads max (`delugeMaxPads`), pads are `soundSources/sound` in kit order (XML stores no MIDI notes); audio forced to 44.1 kHz/16-bit PCM (`ForceDelugeSpec`, mono/stereo preserved, user flags cannot override). Every `<sound>` MUST contain `<defaultParams>` (any param tag) or the firmware never creates a ParamManager and reports `FILE_CORRUPTED`; the kit root also needs `<defaultParams>` + `<selectedDrumIndex>`. Pads use `osc1 type="sample" loopMode="1"` with `zone endSamplePos` = frame count. Reader is path-based (`PathReader`), parses `.XML` kits, resolves refs via SD-root/kit-dir/flattened fallbacks, and keeps pad order. Evidence level E1; real Deluge import pending.
- **Elektron multi-sample `.el`**: writes `<base>_slices.txt` + one `<base>.wav`. Every sample slot references that same WAV and uses `trim-start`/`trim-end`, where `trim-end` is exclusive (`[start,end)`). This is Tonverk's single-file multi-sample mode. Do not emit per-slice filenames unless the runner actually writes them.
- **Akai MPC `.xpm` reader**: path-based (`PathReader`), parses `MPCVObject/Program/Instruments>Instrument/Layers>Layer`. Accepts drum and keygroup programs, skips inactive layers, and resolves `SampleFile`/`SampleName` (extension optional, case-insensitive `.wav`/`.WAV`). Each active layer becomes one slice trimmed by `SampleStart`/`SampleEnd` (`end<=start` or `0` means full file). Chop-based drum kits that reference one WAV from several pads therefore round-trip. Evidence level E1.
- **1010music Blackbox & Bento**: Blackbox 2 and Bento share `<session version="1">` `patch.xml` under `UserPatches/<Type>/<name>/patch.xml`. `-f blackbox` and `-f bento` write `UserPatches/Slicer/<name>/patch.xml` + one shared `<name>.wav` (`track type="slicertrack"`, `noteseq`, `slicer`, `samasst` with `<slices><slice pos="frame"/></slices>`, 128 slices max). `-f bento-kit` (`bentokit`) writes `UserPatches/OneShots/<name>/patch.xml` + `slice01.wav`..`slice16.wav` (`track type="samtrack"`, one `saminst`+`samasst` pair per pad addressed by `celldisppos` `0..15`, then `noteseq`, 16 pads max). Bento `samtrack` params must stay factory-exact: track uses `out3gain`/`fx1send`/`fx2send` and no `trkgain`/`trkpan`/`trkmute`/`trksolo`/`seqplayenable`; `saminst` has no `velscreentrig`. Do not copy blackbox `slicertrack` params into a Bento kit. Bento formats enforce `bentoNameLimit = 18` and strip `.` periods because Bento's patch browser truncates folder names at the first `.` and clips rows past 18 chars (`blablack/patch-press`). Audio forced to 48 kHz/24-bit PCM (`ForceBlackboxSpec`). Reader (`BlackboxReader`) parses `slicertrack`, `granslicertrack` (Shredder), `samtrack` (sorting pads by `celldisppos`), `multisamtrack`, and legacy `Presets/<name>/preset.xml`. Evidence level E1.
- **Device slice limits**: `deviceMaxSlices` in `runner.go` is the single source of truth for per-file slice caps. `canonicalFormat` normalises aliases (`sp404mk2`→`sp404`, `nnxt`→`sxt`, `bw`→`multisample`, `simpler`→`adv`, `txw`→`tx16w`, `ablpreset`/`ablpresetbundle`→`move`, `bentokit`→`bento-kit`) BEFORE lookup and encoder dispatch. Runner clamps `-l` and splits via `groupSlices`; encoders MUST return an error instead of silently truncating. See `docs/device-slice-limits.md` for the full table (XRNI/ADG 92, NN-XT/multisample 104, PGM/EL/OT/DT2 64, PTI 48, XY/OP-1 24, eldrum 8, Move/bento-kit 16, deluge/blackbox/bento 128, SP-404 160, REX2 1024).

- **Release Checksums**: NEVER download binaries to get checksums. Stream `CHECKSUMS.txt` directly from GitHub release via `gh release view vX.Y.Z --json assets` or `curl` to avoid wasting bandwidth/storage.

## Build system

```bash
CGO_ENABLED=0 go build -o chirashi .
```

Single binary, no deps, works on macOS/Linux/Windows for ALL formats including REX/RX2/RCY.

### main.go entry point
Single `main.go` with `main() { cmd.Execute() }`. No build tags, no CGo, no Zig archive.

## Distribution / Release packaging

Release pipeline (.github/workflows/release.yml) triggered by `v*` tag. Pure Go cross-compile — no Zig, no REX SDK, no frameworks.

### All platforms
- `go build -ldflags="-s -w"` for all OS/arch combos
- No framework bundling, no DLLs, no rpath patching
- Static binaries on Linux, self-contained on macOS/Windows

### Archive
- `chirashi-$VERSION-$OS-$ARCH.tar.gz` / `.zip`
- Single binary, extract anywhere

### Release body
- CHECKSUMS.txt
- Single binary, no quarantine issues (no frameworks)

## Testing

- `tests/integration_test.go` — uses pre-built binary via exec.Command
- `tests/encoder_format_test.go` — tests encoders with the binary
- `tests/reader_test.go` — tests readers in-process (no binary needed)
- `tests/processor_test.go` — slice processing unit tests
- `samples/` — real-world test files fallback when `testdata/` missing
- Test helpers (`findTestXRNI`, `findTestSimpler`, `findTestDrumRack`, `findTestREX`) search `testdata/` first, then `samples/`

Run with `go test ./...` — no CGo, no zig, no special flags.

### Validation policy

Most target devices/software are not available locally. A passing round-trip
test only proves chirashi agrees with itself, not that the device accepts the
file.

- Consult public specs, open-source firmware, third-party tools, and real
  exported files before implementing a format.
- Record the strongest evidence level in `docs/validation-status.md`.
- A release candidate may ship a new format at evidence level E1 (structural
  tests). A final release should reach E2 (real fixture). Only claim
  "hardware verified" at E3, with device and firmware noted.
- Never drop a hardware-validation caveat because tests pass.
- New-format roadmap and deferred fixes live in `docs/roadmap.md`.
- Release workflow lives in `docs/release-process.md`.

### REX2 test coverage
- `internal/engine/rex2/rex2_test.go` — encode→decode roundtrips (mono/stereo/24-bit/zero samples/multi-slice), real-file decodes (120Stereo, 120Mono, 120Gated, 240FiveHundredSlices, etc.), legacy RCY/REX, corrupt/too-new input errors, creator info.
- `internal/engine/rex2/types_test.go` — exhaustive PCM↔float exact roundtrip (8/16-bit), strided 24-bit sweep, clamping, NaN handling.
- `internal/engine/encoder_output_test.go` — `EncodeWavContainer` writes back decoded PCM with zero LSB loss at 8/16/24-bit.
- `tests/integration_test.go` — `TestIntegration_REX2ReencodePCMExact`: decode → re-encode `.rx2` → decode again and require bit-identical PCM at 16 and 24-bit.
- `tests/encoder_format_test.go` — format flag matrix; `findTestREX` falls back to `samples/` so REX2 tests run on every OS (no SDK gate).

## Workflow

- User uses `jj` (Jujutsu), not raw git
- `jj describe -m "msg"` updates the working copy commit
- `jj git push --bookmark <name>` pushes to remote
- `jj bookmark set <name> -r @` to move a bookmark
- `jj abandon <rev>` to discard a rev
- `jj rebase -d <dest>` to rebase working copy

## Local tooling

- `mise` for go versioning (`mise.toml`) — Zig no longer needed
- `poetry` for the graphify project (`pyproject.toml`, `.venv/`)
- `graphify` for codebase knowledge graph
- `gh` for GitHub operations (PRs, CI runs)

## Don't

- Don't run `apt install`, `brew install`, or system-wide `pip install` — use local workspaces
- Don't commit `a.out`, `build/`, root `rexconverter`, `internal/engine/libs/`, `internal/engine/Frameworks/` — all in `.gitignore`
- Don't add `bin/` to git — gitignore blocks it
- Don't modify the squashed PR #1 commit (`45c4f3b`) — it's immutable
