# Format validation status

Most formats in chirashi target devices or software that are not available in
this repository. A passing unit test proves the encoder and decoder agree with
each other; it does **not** prove a real device will load the file.

Validation therefore relies on, in order of strength:

1. Public specifications and format documentation.
2. Open-source firmware or third-party tools that read/write the format.
3. Real exported files from the device or software (factory content or user
   exports).
4. Structural and round-trip tests inside chirashi.
5. Actual import on hardware or the target software.

Do not describe a format as device-verified unless it reached evidence level
**E3** in the table below.

<!-- markdownlint-disable MD013 -->

## Evidence levels

| Level | Meaning |
| --- | --- |
| E0 | No reference, no tests |
| E1 | Spec or reference plus synthetic round-trip tests |
| E2 | Real exported file decoded, or output structurally compared to a real file |
| E3 | Output imported successfully on real hardware or the target software |

Confidence is a judgement based on the evidence level, how well the format is
documented, and how many independent references exist.

## How to validate without hardware

1. **Find reference artifacts.** Search factory content, user uploads, GitHub
   projects, and open firmware for files in the target format.
2. **Add a fixture.** Put the file under `testdata/<format>/` and add a short
   `README.md` recording the source, licence, and SHA-256. Large or
   redistributable-unfriendly files can stay local; record the checksum and
   where to get them.
3. **Diff structurally.** Parse the reference with chirashi and compare chunk
   order, field values, naming, sample rate, bit depth, and slice positions
   with chirashi output. Byte-identical output is best but not always required.
4. **Import in software.** Where a free trial or demo is available (Renoise,
   Bitwig, Decent Sampler, SFZ players, Ableton Live trial), import the output
   and confirm the mapping and audio.
5. **Ask for a device test.** Post the fixture and generated output; record who
   tested and on which firmware version.
6. **Record the result** in this file, and log any format quirk in
   `.learnings/LEARNINGS.md`.

## Status table

`Read` means chirashi can import the format. `Write` means chirashi can export
it. `E1`/`E2` are the strongest evidence currently available.

| Format | Flag / extension | Read | Write | Evidence | Confidence | Notes / next action |
| --- | --- | :---: | :---: | :---: | --- | --- |
| WAV | `wav` | yes | yes | E2 | High | Base format; cue markers and odd-size padding covered by tests |
| AIFF | `aif`, `aiff` | yes | yes | E1 | Medium | Writer emits 16-bit only; 80-bit extended write is still open |
| CAF | `caf` | yes | yes | E1 | Medium | 44.1 kHz path only; ALAC output not implemented |
| REX2 | `rx2` | yes | yes | E2 | High | Real files plus bit-exact PCM re-encode and decode tests |
| REX (legacy) | `rex` | yes | no | E2 | High (read) | REX1 write support is still open |
| RCY | `rcy` | yes | no | E2 | High (read) | ReCycle document, read-only |
| Renoise XRNI | `xrni` | yes | yes | E2 / E1 | High read, medium write | Real sample read; writer has round-trip test |
| Ableton Drum Rack | `adg` | yes | yes | E2 / E1 | Medium | Real sample read; writer is structural |
| Ableton Simpler | `adv`, `simpler` | yes | yes | E2 / E1 | Medium | Real `.adv` read; writer has round-trip test |
| Ableton Live Set | `als` | yes | yes | E1 | Low–medium | Synthetic only; needs a real `.als` fixture |
| Octatrack | `ot` | yes | yes | E2 / E1 | Medium | Reader needs companion WAV; check a real project export |
| Digitakt II | `dt2pst` | yes | yes | E2 / E1 | Medium–high | Real sample read; writer has round-trip test |
| Elektron Tonverk | `eldrum` | yes | yes | E1 | Low–medium | Release candidate; 8-pad kit needs real Tonverk import |
| OP-XY | `xy` | yes | yes | E1 | Low–medium | Synthetic only; needs a real preset ZIP |
| Bitwig multisample | `multisample`, `bw` | yes | yes | E1 | Low–medium | Synthetic only; needs a real `.multisample` fixture |
| Akai MPC (modern) | `xpm` | yes | yes | E1 | Low–medium | Reads drum + keygroup XML and companion WAVs; trim points tested synthetically |
| Akai MPC (legacy) | `pgm` | yes | yes | E1 | Low–medium | Synthetic only; needs a real PGM |
| Reason NN-XT | `sxt`, `nnxt` | yes | yes | E1 | Low–medium | Synthetic only; needs a real SXT |
| Polyend Tracker | `pti` | yes | yes | E1 | Medium | Well documented; still needs a real PTI fixture |
| Roland SP-404 MKII | `sp404`, `sp404mk2` | yes | yes | E1 | Low–medium | Directory layout; needs an SD-card import test |
| Elektron multi-sample | `el` | no | yes | E1 | Low | Single shared WAV + `trim-start`/`trim-end`; mapping now references existing audio |
| OP-1 drum kit | `aif-op1` | via AIFF | yes | E1 | Medium | APPL metadata and 24-slice limit; needs OP-1 import |
| SFZ | `sfz` | no | yes | E1 | Medium | Open spec; verify with at least two SFZ players |
| Decent Sampler | `ds` | no | yes | E1 | Medium | Verify in Decent Sampler app |
| Amiga 8SVX/16SV | `8svx`, `16sv`, `iff` | yes | yes | E1 | Medium | Real-file tests are gated on missing `testdata/paketti` files |
| Yamaha TX16W | `tx16w`, `txw`, `w01`–`w32` | yes | yes | E1 | Low–medium | Real-file test gated on missing fixture |
| ProTracker MOD | `mod` | yes | no | E1 | Medium | Real-file test gated on missing fixture |
| EXS24 | — | — | — | E0 | None | Not implemented (TODO) |
| Akai MPC Sample project | `.xpj` | — | — | E0 | None | Blocked: needs a real device template |
| Ableton Move | `move`, `ablpreset` | yes | yes | E1 | Low–medium | ZIP drum kit (`Preset.ablpreset`, `BundleInfo.json`, WAVs); reverse-engineered schema 1.8.3; needs a real Move import |
| Synthstrom Deluge | `deluge`, `.XML` | yes | yes | E1 | Low–medium | Kit XML + per-slice WAVs; derived from open-source firmware loader; needs a real Deluge import |
| 1010music Blackbox | `blackbox`, `.xml` | yes | yes | E1 | Low–medium | Slicer patch + WAV; encoder matches the `blackbook` template byte-for-byte (modulo BOM); reader parses `blackbook`-generated slicer/one-shot/multisample fixtures; needs a real blackbox import |
| 1010music Bento | `bento`, `bento-kit`, `.xml` | yes | yes | E1 | Low–medium | Shares `session version="1"` `patch.xml` with blackbox 2 (`UserPatches/Slicer/` 128-slice slicer + `UserPatches/OneShots/` 16-pad drum kit); enforces 18-char period-free folder names confirmed on Bento firmware (`bento1.bin` via `patch-press`); needs a real Bento import |

## Current fixtures

Real files committed under `samples/`:

- `Winstons - Amen, Brother (ver.1).rx2` — REX2.
- `SM101_brk_Bongo Bar_110bpm.xrni` — XRNI.
- `SOLE DISPLAY.dt2pst` — Digitakt II.
- `sample.ot` — Octatrack sidecar.
- `ableton_kit/*.adv`, `*.adg` — Ableton Simpler and Drum Rack.

Checksums live in `samples/README.md`. Provenance and licensing for these
files are **not fully verified**: they were collected from third-party
open-source test suites and public web sources. Do not assume they are cleared
for redistribution, and record source/license before adding new fixtures.

There is no committed `testdata/` tree. Tests that expect
`testdata/paketti/test.mod`, `voice.8svx`, or `test.w01` skip when those files
are absent. Adding a small, licence-clear fixture set is one of the highest
value documentation/testing tasks.

## Release gate

- A release candidate may ship a new format at **E1**, provided the docs state
  that hardware validation is pending.
- A final release that advertises a new format should reach **E2**.
- Only mark a format **hardware verified** after **E3**, including the device
  model and firmware version.
- Never remove a hardware-validation caveat just because tests pass.

<!-- markdownlint-enable MD013 -->
