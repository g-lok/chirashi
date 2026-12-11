# Learnings

Corrections, insights, and knowledge gaps captured during development.

**Categories**: correction | insight | knowledge_gap | best_practice

---

## [LRN-20260812-REX-CODE] insight

**Logged**: 2026-08-12T12:05:00Z
**Priority**: critical
**Status**: promoted
**Area**: backend

### Summary
Reverse-engineered bit-perfect REX2 DWOP encoding via bitstream parity analysis

### Details
Achieving bit-parity with the original REX2 SDK requires exact symmetry with the decoder's internal state machine:

1. **Predictor Symmetry**: 
   The encoder's `predictorResidual` must exactly invert the decoder's `applyPredictor`. 
   - Case 1: `res = sample - d0`
   - Case 2: `res = (sample - d0) - d1`
   - Case 3: `res = ((sample - d0) - d1) - d2`
   - Case 4: `res = (((sample - d0) - d1) - d2) - d3`
   Previous implementation used an incorrect cumulative subtraction order.

2. **Stereo Channel Coupling**:
   Stereo frames are encoded as `Left` followed by `Delta`. The bitstream for the Delta channel starts immediately after the Left channel's variable-length code, sharing the same 32-bit word boundary until the end of the SDAT chunk.

3. **Word Alignment Padding**:
   The SDAT chunk payload must be padded with zeros to a 4-byte (32-bit) boundary. Failure to pad causes ReCycle to reject the file because the DWOP stream reader expects full words.

4. **SLCE Chunk Metadata**:
   Slices must be sorted by `SampleStart` in the SLCL container.

### Suggested Action
Always use bit-by-bit bitstream comparison against known-good SDK files when modifying the DWOP state machine.

### Metadata
- Source: exploration
- Related Files: internal/engine/rex2/encoder.go, internal/engine/rex2/dwop.go
- Tags: rex2, compression, audio, reverse-engineering
- Promoted: AGENTS.md, README.md

---

---

## [LRN-20260812-V110] best_practice

**Logged**: 2026-08-12T12:15:00Z
**Priority**: medium
**Status**: promoted
**Area**: backend

### Summary
Implemented "Open Ecosystem" formats (SFZ, Decent Sampler, MPC XPM)

### Details
1. **SFZ**: Uses `offset` and `end` opcodes to map slices in a companion WAV. This avoids splitting audio into multiple files and preserves high fidelity.
2. **Decent Sampler**: XML-based (.dspreset). Maps regions using `start` and `end` attributes.
3. **Akai MPC XPM**: Maps up to 128 slices to Pads/Instruments. Critical for modern MPC hardware workflow.
4. **Sample Rate Auto-Detection**: Pipeline now defaults to source rate if -s is omitted, improving UX for multi-rate libraries.

### Suggested Action
Verify XPM compatibility with MPC Software 2.11+.

### Metadata
- Source: feature_expansion
- Related Files: internal/engine/encoder_sfz.go, internal/engine/encoder_ds.go, internal/engine/encoder_xpm.go
- Tags: sfz, mpchardware, decentsampler
- Promoted: README.md, AGENTS.md

---

---

## [LRN-20260813-CI] correction

**Logged**: 2026-08-13T20:25:00Z
**Priority**: high
**Status**: promoted
**Area**: infra

### Summary
Fix Windows-specific glob failure in release checksum generation

### Details
GitHub Actions release workflow failed on Windows matrix job because `sha256sum *.tar.gz *.zip` attempted to match both extensions. Windows only produces `.zip`, causing `*.tar.gz` to fail the shell command.

### Suggested Action
Use single wildcard `sha256sum filename.*` or ignore missing files in CI scripts.

### Metadata
- Source: ci_failure
- Related Files: .github/workflows/release.yml
- Tags: github-actions, ci, windows
- Promoted: AGENTS.md

---

---

## [LRN-20260817-BATCH] best_practice

**Logged**: 2026-08-17T17:00:00Z
**Priority**: high
**Status**: promoted
**Area**: backend

### Summary
Implemented fault-tolerant batch processing for directory conversion

### Details
When processing thousands of files (e.g., Rhythm Lab collection), a single corrupted or redirected download (HTML page) can halt the entire pipeline. 
1. **Runner Fault Tolerance**: Wrapped file processing in a loop that logs errors to `os.Stderr` and continues.
2. **Explicit Format Validation**: Added explicit detection for `<!DOCTYPE html>` to identify failed web downloads early.
3. **Contextual Errors**: Enhanced errors to include the source filename in batch output.

### Suggested Action
Always prefer "log and continue" for batch CLI operations unless the error is systemic (e.g., Disk Full).

### Metadata
- Source: user_feedback
- Related Files: internal/engine/runner.go, internal/engine/rex2/reader.go
- Tags: batch-processing, robustness, fault-tolerance
- Promoted: AGENTS.md, CHANGELOG.md

---

---

## [LRN-20260817-DT2] insight

**Logged**: 2026-08-17T18:00:00Z
**Priority**: low
**Status**: resolved
**Area**: backend

### Summary
Removed hardcoded name artifact in DT2 binary template

### Details
Reverse-engineered binary formats often contain strings from the original reference file. In `internal/engine/encoder_dt2pst.go`, the sequence `"SOLE DISPLAY"` was present in the bytecode header. While technically overwritten by dynamic logic, it created confusion and potential for partial name leakage if the overwrite logic failed.

### Suggested Action
Replace string literals in binary templates with `0x00` padding to clarify they are variable slots.

### Metadata
- Source: code_audit
- Related Files: internal/engine/encoder_dt2pst.go
- Tags: dt2, digitakt, binary-format

---

---

## [LRN-20260817-OP1] insight

**Logged**: 2026-08-17T19:00:00Z
**Priority**: low
**Status**: resolved
**Area**: backend

### Summary
OP-1 original_folder constraints and behavior

### Details
The `original_folder` field in OP-1 metadata is used to group patches on the device. Hardware limits:
- **Length**: 10 characters max.
- **Characters**: Alphanumeric and basic separators only.
- **Behavior**: If missing or invalid, the device uses standard factory categories. 
`chirashi` now defaults to `chirashi` and provides a `--category` flag with automatic sanitization.

### Metadata
- Source: research
- Related Files: internal/engine/encoder_op1.go, internal/engine/runner.go
- Tags: op-1, metadata, categorization

---

---

## [LRN-20260911-WAVEX] insight

**Logged**: 2026-09-11T20:55:00Z
**Priority**: high
**Status**: resolved
**Area**: backend

### Summary
Implemented WAVE_FORMAT_EXTENSIBLE (65534) and IEEE Float (3) support

### Details
WAV files using the extensible header (`0xFFFE`) require parsing the 16-byte `SubFormat` GUID to determine the actual encoding.
1. **Format Detection**: Updated `readWAVFullFmt` to extract the underlying format code from `SubFormat.Data1`.
2. **Float Decoding**: Added support for 32-bit and 64-bit IEEE Float formats using `math.Float32frombits` and `math.Float64frombits`.
3. **Consistency**: Standardized all reader modules (`xrni`, `ot`, `dt2pst`, `xy`) to use the centralized WAV helpers, ensuring consistent support for all WAV subtypes regardless of container.

### Metadata
- Source: feature_request
- Related Files: internal/engine/reader_wav.go, internal/engine/reader_xrni.go
- Tags: wav, audio-formats, extensible-header, float-audio

---

## [LRN-20260915-RELEASE-CHECKSUMS] best_practice

**Logged**: 2026-09-15T18:30:00Z
**Priority**: high
**Status**: resolved
**Area**: release

### Summary
Stream release checksums via STDOUT during Homebrew/Scoop manifest updates

### Details
When updating downstream package manager repositories (Homebrew tap `chirashi.rb`, Scoop bucket `chirashi.json`), never download release archives (`.tar.gz` / `.zip`) to the local working directory. Use `gh release download <tag> -p "CHECKSUMS.txt" -O -` to output `CHECKSUMS.txt` directly to STDOUT in memory. This prevents leaving downloaded release archives in the local repository. Note: Generic `*.zip` must not be added to `.gitignore` because OP-XY presets use `.preset.zip`. Use `chirashi-*.zip` and `*.tar.gz` in `.gitignore` instead.

### Metadata
- Source: user_feedback
- Related Files: .gitignore, .github/workflows/release.yml
- Tags: release, github-cli, gitignore, package-managers

---

---

## [LRN-20260927-001] correction

**Logged**: 2026-09-27T22:30:00Z
**Priority**: high
**Status**: promoted
**Area**: backend | tests

### Summary
Fixed major cue marker drift and over-slicing in REX2 conversions.

### Details
Found multiple bugs causing broken slices in Dirtywave M8 (WAV + cues) output:
1. REX2 `StrictSlices` mode was incorrectly returning ALL transient markers (200+) instead of just manually set/locked slices.
2. `RenderLoopPreview` derived frame positions from PPQ/tempo, causing rounding drift.
3. Resampling (`ForceSampleRate`) updated PCM but didn't scale cue marker positions.
4. Mono downmix only updated channel metadata for the first slice.

### Suggested Action
- Use `SampleStart` (exact frames) for all cue positions.
- Always scale `CuePoints[i].Position` during resampling.
- Ensure integration tests check for EXACT slice counts to catch transient detection regressions.

### Metadata
- Source: user_feedback
- Related Files: internal/engine/rex2/reader.go, internal/engine/bridge.go, internal/engine/resample.go, internal/engine/runner.go, tests/integration_test.go
- Tags: rex2, cue-markers, resampling, regression
- Promoted: AGENTS.md

---

---

## [LRN-20260927-002] best_practice

**Logged**: 2026-09-27T22:55:00Z
**Priority**: medium
**Status**: promoted
**Area**: backend | cli

### Summary
Implemented structured diagnostic and dry-run modes.

### Details
Added `--info` and `--dry-run` to enable read-only inspection of all supported formats.
Implemented `Inspect()` method on `InputReader` interface to allow format-specific metadata extraction without reader-specific type asserting in the CLI layer.
Used YAML multi-doc (`---`) for batch output to keep it human-readable and machine-parseable by default.

### Suggested Action
Use `--dry-run` in integration tests to verify transformation plans without disk IO.

### Metadata
- Related Files: internal/engine/diagnostic.go, internal/engine/reader.go
- Tags: cli, diagnostic, dry-run
- Promoted: AGENTS.md

## [LRN-20261206-PCM] best_practice

**Logged**: 2026-12-06T00:00:00Z
**Priority**: high
**Status**: promoted
**Area**: backend | tests

### Summary
Symmetric PCM↔float scaling is mandatory for bit-exact audio round-trips

### Details
`PCMToFloat32` divided by `2^(n-1)` while `Float32ToPCM` multiplied by
`2^(n-1)-1`. Decoding a 24-bit REX2, re-encoding it, and decoding again shifted
307,139 of 614,442 samples by 1 LSB (max diff 1). The DWOP codec was blamed for
months, but the codec was lossless — the error came from the normalization
helpers. The same asymmetry existed in `EncodeWavContainer` (and 8-bit WAV used
`*127 + 128`, producing 1..255 instead of 0..255).

Rule: both directions must share `scale = 2^(n-1)`; encode side rounds with
`math.Round` and clamps to `[-scale, scale-1]`. Exhaustive round-trip tests catch
this in milliseconds; byte-level integration tests catch pipeline regressions.

### Suggested Action
- Never use `32767`/`8388607` as an encode scale when the matching decode uses
  `32768`/`8388608`.
- Add a decode→encode→decode integration test whenever a lossy container is
  involved and assert identical PCM.

### Metadata
- Source: user_feedback
- Related Files: internal/engine/rex2/types.go, internal/engine/encoder.go, internal/engine/rex2/types_test.go, tests/integration_test.go
- Tags: rex2, pcm, scaling, regression, audio
- Promoted: AGENTS.md, CHANGELOG.md

---

## [LRN-20261206-PKGDOC] knowledge_gap

**Logged**: 2026-12-06T00:00:00Z
**Priority**: medium
**Status**: promoted
**Area**: docs

### Summary
pkg.go.dev shows "There is no documentation for this package" for CLI repos without a package doc comment

### Details
A `package main` module still gets a Documentation section on pkg.go.dev, but it
is populated only from the package doc comment. Without `doc.go`, the page
renders the README and a bare directory listing ("cmd" with an empty synopsis).
Fix for CLI projects:

1. `doc.go` at module root with `// Command <name> ...` and a synopsis in the
   first sentence.
2. One-line package comments for every non-internal package (`cmd`).
3. Doc comments on exported identifiers (e.g. `Execute`).
4. README with a `pkg.go.dev/badge/...` Go Reference badge so the two surfaces
   link to each other.

pkg.go.dev re-indexes on the next fetch request; new tags appear after the
release is published. `go install <module>@latest` works regardless.

### Metadata
- Source: research
- Related Files: doc.go, cmd/doc.go, internal/engine/doc.go, README.md
- Tags: pkg.go.dev, documentation, cli, go-install
- Promoted: README.md


---

## [LRN-20261206-SPLIT-O] insight

**Logged**: 2026-12-06T17:30:00Z
**Priority**: critical
**Status**: promoted
**Area**: backend

### Summary
Implicit device-limit splits with `-o` overwrote earlier chunks

### Details
`outputBaseName` only added chunk suffixes when `cfg.SliceLimit > 0`.
Formats with a `deviceMaxSlices` cap (e.g. `dt2pst`, `eldrum`) can split even
when the user did not pass `-l`, because the runner raises the local split
limit to the device cap. With `-o out/kit`, every chunk then resolved to the
same base path and later writes replaced earlier ones, silently losing audio.

Fix: treat the output path as a single-file target only when `suffix == ""`.
Whenever the runner produced more than one chunk, use the path as a base
pattern and append `_01`, `_02`, ... regardless of whether `-l` was explicit.

### Suggested Action
Any test for a split-capable format must cover `-o` without `-l` and assert
that chunk count and total slice count are preserved.

### Metadata
- Source: implementation
- Related Files: internal/engine/runner.go, tests/eldrum_test.go
- Tags: output-path, splitting, device-limits, data-loss
- Promoted: docs/device-slice-limits.md, AGENTS.md

---

## [LRN-20261207-MOVE] insight

**Logged**: 2026-12-07T00:00:00Z
**Priority**: medium
**Status**: promoted
**Area**: backend

### Summary
Ableton Move kits are ZIP bundles, not a bare `.ablpreset` file

### Details
A `.ablpresetbundle` is a ZIP containing `Preset.ablpreset`,
`BundleInfo.json`, and `Samples/*.wav`. The preset nests
instrumentRack -> drumRack -> drumCell. Pads use `receivingNote` 36..51 (16
pads); `deviceData.sampleUri` is a relative in-bundle path. Audio is 44.1 kHz,
16-bit PCM; mono and stereo are both accepted. The drumCell block has 43
parameters and `Voice_Envelope_Hold` should be the slice length plus a short
tail (0.1 s). Top-level `lockId`/`lockSeal` appear on working presets.

Reader ordering must use `receivingNote`, not ZIP order, or round-trips scramble
the pad grid.

### Suggested Action
When adding Move tests, assert pad notes, hold values, sampleUri paths, and
audio format. Real Move import is still needed before claiming E2/E3.

### Metadata
- Source: research
- Related Files: internal/engine/encoder_move.go, internal/engine/reader_move.go
- Tags: ableton-move, ablpresetbundle, zip, drum-rack
- Promoted: AGENTS.md, docs/validation-status.md

---

## [LRN-20261207-DELUGE] insight

**Logged**: 2026-12-07T00:00:00Z
**Priority**: high
**Status**: promoted
**Area**: backend

### Summary
Deluge kits load as FILE_CORRUPTED unless every sound creates a ParamManager

### Details
`Kit::readFromFile` delegates each `<sound>` to `Sound::readFromFile`. A sound
with no param tags never creates a `ParamManagerForTimeline`, and the kit is
rejected. Adding a `<defaultParams>` element (even empty or with only
`oscAVolume`/`volume`/`envelope1`) triggers `ENSURE_PARAM_MANAGER_EXISTS` ->
`createParamManagerForLoading`, which sets up patching, calls `initParams`, and
backs the manager up with the song.

The kit root needs the same treatment: `<defaultParams>` plus
`<selectedDrumIndex>` so the loader can set the selected pad.

Other firmware facts:
- A kit is `<root>/KITS/<name>.XML` plus samples under `<root>/SAMPLES/`.
- `soundSources` order is the pad order; MIDI notes are not stored.
- Sample lookup tries the real SD-root path, a bare filename inside
  `KITS/<kitName>/`, then the flattened `SAMPLES/...` alternate.
- Real pads use `osc1 type="sample" loopMode="1"` (ONCE) and
  `zone endSamplePos` equal to the frame count.

### Suggested Action
When generating Deluge kits, always emit per-sound `<defaultParams>` and a
root `<defaultParams>`. Round-trip tests must re-read the generated XML and
assert pad count, frame lengths, and sample references.

### Metadata
- Source: research
- Related Files: internal/engine/encoder_deluge.go, internal/engine/reader_deluge.go
- Tags: synthstrom-deluge, xml, param-manager, drum-kit
- Promoted: AGENTS.md, docs/validation-status.md, docs/roadmap.md

---

## [LRN-20261210-EL] correction

**Logged**: 2026-12-10T00:00:00Z
**Priority**: high
**Status**: promoted
**Area**: backend

### Summary

EL mapping must reference the WAV that is actually written

### Details

The `.el` writer emitted `sample = 'slice_01.wav'`, `slice_02.wav`, … but the
runner only ever wrote one `<base>.wav`. Every sample slot pointed at a missing
file. Tonverk multi-sample mappings support a single-file mode: all slots
reference the same WAV and select a region with `trim-start`/`trim-end`.
Real single-file exports use `trim-end` equal to the next `trim-start`, so the
range is `[start, end)` — trim-end is exclusive, unlike SFX loop ends.

### Suggested Action

Emit `sample = '<base>.wav'` plus `trim-start`/`trim-end` from cue positions.
A CLI test must parse the mapping's sample slot and `os.Stat` the referenced
file, so a missing companion WAV fails the suite.

### Metadata

- Source: correction
- Related Files: internal/engine/encoder_el.go, internal/engine/runner.go
- Tags: elektron, el, multi-sample, trim, tonverk
- Promoted: AGENTS.md, README.md, docs/validation-status.md

---

## [LRN-20261210-XPM] best_practice

**Logged**: 2026-12-10T00:00:00Z
**Priority**: medium
**Status**: promoted
**Area**: backend

### Summary

XPM drum pads are keygroup Instruments with trimmed WAV regions

### Details

`.xpm` has two shapes under the same `MPCVObject` root: `Program type="Drum"`
(pads) and `Program type="Keygroup"` (multi-samples). Both store audio in
`Program/Instruments/Instrument/Layers/Layer`. A chop-based drum program writes
one WAV and gives each pad the same `SampleName` with different
`SampleStart`/`SampleEnd`, so a reader must trim the referenced WAV per layer.

Other facts:

- `SampleName` is normally the filename without extension; the file uses
  uppercase `.WAV` on MPC hardware.
- `SampleEnd=0` means "to the end of the file".
- `Active` may be `True`/`true`, `False`/`false`, and may be absent.
- Sample lookup is relative to the `.xpm` directory, not a global library.

### Suggested Action

Implement `.xpm` readers as `PathReader`, resolve headers case-insensitively on
Linux, and test a drum round-trip plus a keygroup fixture with uppercase
`.WAV` and `SampleEnd=0`.

### Metadata

- Source: research
- Related Files: internal/engine/reader_xpm.go, internal/engine/encoder_xpm.go
- Tags: akai, mpc, xpm, keygroup, drum-program
- Promoted: AGENTS.md, README.md, docs/validation-status.md

## [LRN-20261211-BLACKBOX] best_practice

**Logged**: 2026-12-11T00:00:00Z
**Priority**: medium
**Status**: promoted
**Area**: backend

### Summary

1010music blackbox has two XML dialects and shares `.xml` with Deluge

### Details

Blackbox slicer patches use `document → session version="1" → track
type="slicertrack"` with cells `noteseq`, `slicer`, `samasst` in that order.
The sample asset holds `filename`, `samstart`/`samlen`, loop points, and
`<slices><slice pos="frame"/></slices>`. Patches carry a UTF-8 BOM. Limit is
128 slices (`MAX_SLICES`).

Legacy blackbox 1.x / tangerine / bitbox presets use flat `<cell type="sample">`
slots plus `<cell type="asset">` entries with the real filename. Asset cells
may omit `samstart` (audio is pre-trimmed) and use `samlen` only.

Because Deluge kits also use `.xml`, extension-only dispatch is ambiguous.
Resolve it by probing file contents: root `<kit>` is Deluge, root `<document>`
is 1010music. `DetectReaderFor` tries each candidate reader's `Probe`.

### Suggested Action

Keep `.xml` dispatch content-based. When adding another `.xml` format, make its
`Probe` validate the root element and fail fast so candidate ordering does not
matter.

### Metadata

- Source: research (`blackbook`, ConvertWithMoss)
- Related Files: internal/engine/reader_blackbox.go,
  internal/engine/encoder_blackbox.go, internal/engine/reader.go
- Tags: 1010music, blackbox, slicer, xml, dispatch
- Promoted: AGENTS.md, README.md, docs/validation-status.md, docs/roadmap.md
