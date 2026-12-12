# Roadmap and deferred work

This file records what comes next and how to approach it. Most target
devices/software are not available locally, so every format starts with
research, not code. See `docs/validation-status.md` for evidence levels.

## Ranked new formats

Order is by expected value, reference availability, and implementation cost.
Take one format per branch.

### 1. Ableton Move — implemented (E1)

- **Status.** `.ablpresetbundle` encoder and reader implemented. The container
  is a ZIP with `Preset.ablpreset`, `BundleInfo.json`, and `Samples/*.wav`.
  Pads use MIDI notes 36..51 (16 pads). Audio is 44.1 kHz/16-bit PCM.
  Validated structurally and by round-trip tests; real Move import is still
  pending.
- **Remaining.** Import a generated bundle on a real Move, record firmware in
  `docs/validation-status.md`, and promote the format from E1 to E3.
- **Why first.** Move is close to Ableton formats chirashi already handles
  (`.adv`, `.adg`, `.als`), so existing XML/ZIP helpers should be reusable.
- **Target artifact.** `.ablpresetbundle` ZIP drum kit. Confirmed from working
  bundles and third-party tools; `Preset.ablpreset` is the actual device
  preset, not the container.
- **Research checklist.**
  - Export a drum rack from Move and inspect the file container.
  - Compare with exported `.adg`/`.adv` XML where possible.
  - Find third-party Move preset tools and open-source parsers.
  - Identify slice/pad limit, sample rate, bit depth, and path rules.
- **Implementation.**
  - `internal/engine/encoder_move.go`, plus a reader if the format is
    self-contained.
  - Register output in `runner.go`, add the flag to `cmd/root.go`, and add the
    limit to `deviceMaxSlices`.
  - Reuse `canonicalFormat` for any alias.
- **Done when.** Encode → read round-trip passes, a real Move export parses,
  and the format has a `docs/validation-status.md` row.

### 2. Akai MPC Sample

- **Status.** Blocked on a real device template or exported project. The
  project/preset extension needs confirmation from an actual export.
- **Why second.** Adds a modern standalone sampler distinct from the existing
  MPC `.xpm`/`.pgm` outputs.
- **Research checklist.**
  - Obtain one exported project with at least two samples.
  - Identify container (ZIP/XML/binary) and sample path rules.
  - Confirm pad count, sample rate, bit depth, and mono/stereo constraints.
  - Find public templates or third-party tools.
- **Done when.** A template-driven encoder produces a file that opens on the
  device, not just a structurally plausible file.

### 3. Synthstrom Deluge — implemented (E1)

- **Status.** Deluge kit XML encoder and reader implemented. A kit is a single
  XML file under `KITS/` plus one WAV per pad under `SAMPLES/<kit>/`. Pads are
  `soundSources/sound` entries in kit order; audio is forced to 44.1 kHz/16-bit
  PCM. Validated against the open-source firmware loader and by round-trip
  tests; real Deluge import is still pending.
- **Remaining.** Import a generated kit on real hardware, record the firmware
  version in `docs/validation-status.md`, and promote the format from E1 to E3.
- **Why third.** Deluge firmware is open source, so the format can be derived
  from code rather than guessed.
- **Reference.** `SynthstromAudible/DelugeFirmware` on GitHub (`Kit::readFromFile`,
  `Sound::readFromFile`, `Sound::createParamManagerForLoading`). Real kit
  exports confirm the `KITS/*.XML` + `SAMPLES/` layout.
- **Firmware facts captured.**
  - Each `<sound>` must create a ParamManager or the kit loads as
    `FILE_CORRUPTED`. A `<defaultParams>` block per sound is enough; the loader
    calls `createParamManagerForLoading` before reading it.
  - The kit root also needs `<defaultParams>` and `<selectedDrumIndex>`.
  - Pad order is the `soundSources` order; the XML does not store MIDI notes.
  - Sample references may be SD-root paths (`SAMPLES/<kit>/sliceNN.wav`) or
    bare filenames inside `KITS/<kitName>/`; the firmware tries several
    alternate paths.
  - A pad sample uses `osc1 type="sample"` with `loopMode="1"` (ONCE) and
    `zone endSamplePos` set to the frame count.
- **Done when.** A generated kit opens on firmware and all pads map to the
  intended slices.

### 4. 1010music Blackbox — implemented (E1)

- **Status.** Slicer patch encoder and reader implemented. A patch is one XML
  file (`patch.xml`) plus one shared WAV under
  `UserPatches/Slicer/<name>/`. Slice boundaries are frame positions in
  `<slices><slice pos="..."/></slices>`. Audio is forced to 48 kHz/24-bit PCM.
  The reader also accepts legacy `Presets/<name>/preset.xml` flat-cell dialects
  (blackbox 1.x, tangerine, bitbox). Validated against `blackbook` (MIT) and
  ConvertWithMoss (LGPLv3) and by round-trip tests; real blackbox import is
  still pending.
- **Remaining.** Import a generated patch on a real blackbox (record firmware
  in `docs/validation-status.md`) and promote the format from E1 to E3. Also
  confirm the exact firmware version that introduced `patch.xml` versus
  `preset.xml`.
- **Why fourth.** 1010music published enough schema detail through third-party
  open-source tools to implement both directions without hardware.
- **Reference.** `blackbook` patch templates and ConvertWithMoss
  `Music1010Creator`/`Music1010Detector`.
- **Firmware facts captured.**
  - blackbox 2 firmware 3.x saves `track type="slicertrack"` with `noteseq`,
    `slicer`, and `samasst` cells in that order.
  - The sample asset stores `filename`, `samstart`/`samlen`, and loop points;
    slices are frame offsets, sorted, including 0.
  - Max 128 slices per slicer patch (`MAX_SLICES`).
  - Patch files carry a UTF-8 BOM.
  - Legacy presets use flat `<cell type="sample">` slot references plus
    `<cell type="asset">` entries with key/velocity ranges.
  - Sample references use backslash paths; the companion WAV normally sits
    beside the patch file.
- **Done when.** A generated patch opens on firmware and every slice plays from
  the intended pad.

### 5. 1010music Bento — implemented (E1)

- **Status.** Both Bento slicer (`-f bento`) and 16-pad OneShots drum kit
  (`-f bento-kit`) encoders and reader support implemented. Bento shares the
  `<session version="1">` `patch.xml` format with blackbox 2 under
  `UserPatches/Slicer/<name>/` (128 slices, one shared WAV) and
  `UserPatches/OneShots/<name>/` (16 pads, `samtrack` with one
  `saminst`+`samasst` pair per pad addressed by `celldisppos` `0..15`, plus
  `noteseq`). Folder names are sanitised to strip periods and capped at 18
  characters. Reader sorts `samtrack`/`looptrack` pads by `celldisppos` and
  handles `granslicertrack` (Shredder).
- **Remaining.** Import generated `Slicer` and `OneShots` patches on a real
  Bento (record firmware in `docs/validation-status.md`) and promote from E1 to
  E3.
- **Reference.** `blablack/patch-press` (`bento.py`, verified against
  `bento1.bin` firmware and 236 factory patches) and `nightanvil/blackbook`
  (`templates.py`).
- **Firmware facts captured.**
  - Seven hardcoded `UserPatches/<Type>/` roots: `Granular`, `Loops`,
    `OneShots`, `SampInst`, `Slicer`, `Shredder`, `Wavetable`.
  - Patch folder must be flat (exactly one level below `<Type>/`); nested
    subfolders appear in the file browser but fail to load.
  - Browser truncates folder names at the first `.` period and clips display
    rows past 18 characters (`bentoNameLimit = 18`).
  - `OneShots` kits are `track type="samtrack"` with up to 16 pads (2 rows of
    8, `celldisppos` `0..7` top row, `8..15` bottom row). Device-saved kits use
    interleaved row order (`8, 0, 9, 1, ...`); reader sorts by `celldisppos`.
- **Done when.** Generated `Slicer` and `OneShots` patches open on Bento
  firmware and trigger all slices/pads as intended.

## Definition of done for a new format

1. Public reference found (spec, source code, or real file).
2. Reader and writer implemented, or a documented reason for one direction.
3. Encode → decode round-trip test.
4. Real fixture added where licensing allows, with source and checksum noted.
5. Device limit recorded in `deviceMaxSlices` and
   `docs/device-slice-limits.md`.
6. `--format` help, README matrix, and per-format section updated.
7. `docs/validation-status.md` row with honest evidence level.
8. Oversized input splits or fails, never silently truncates.

## Deferred fixes and known gaps

Priority is roughly top to bottom.

<!-- markdownlint-disable MD013 -->

| Item | Why it matters | Notes |
| --- | --- | --- |
| `testdata/` fixtures | Real-file tests skip in a clean checkout | Add small MOD/8SVX/TX16W/PTI/XY fixtures with licences |
| REX1 write | Legacy `.rex` is read-only | Needs DWOP-era encoder work |
| D2PST `manifest.xml` lookup | Companion WAV must match filename today | Read manifest to resolve non-matching names |
| AIFF 80-bit write | Non-44.1 kHz AIFF output is approximate | Implement extended-float encoding |
| OT companion WAV read | Reader needs a WAV beside the `.ot` | Extract embedded audio or document extraction |
| CAF ALAC | Only PCM is written | Requires an external encoder |
| EXS24 output | Requested feature | New format, no reference yet |
| Multi-channel output | Only mono/stereo handled | Larger engine change; defer |
| Hardware validation | Tonverk, MPC, OP-1, OP-XY, Deluge, blackbox, Bento | Record device + firmware in validation status |

<!-- markdownlint-enable MD013 -->

## Suggested next step

If hardware is available: validate the Tonverk `.eldrum` output, the Ableton
Move `.ablpresetbundle` output, the Deluge kit output, and the blackbox/Bento
slicer patches, then promote each format once it imports cleanly.

If hardware is not available: gather real fixtures for formats that already
have encoders (PTI, XY, XPM, PGM, SXT, SP-404, `.el`, Move, Deluge,
blackbox/Bento). This raises confidence without writing new format code, and
makes the next release more trustworthy. Akai MPC Sample remains blocked on a
real project template and is the next research target.
