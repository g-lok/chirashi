# Device slice limits — audit and plan

Status: release candidate. Tonverk `.eldrum`, Ableton Move
`.ablpresetbundle`, and Synthstrom Deluge kit support are implemented and
covered by structural tests; real hardware/software import validation is still
pending.

## Why `deviceMaxSlices` is incomplete

`deviceMaxSlices` only controls runner auto-splitting. It was added
piecemeal as formats gained split support; it is not a complete capability
registry. Several encoders instead cap/truncate internally, and some CLI
format aliases bypass the table entirely.

## Rules

1. `deviceMaxSlices` is the single source of truth for per-output-file slice
   limits. `0` means no hard cap.
2. Runner clamps user `-l` to the device limit, then splits with
   `groupSlices`. Inputs are never truncated.
3. Encoders must reject oversized input with an error. They must not silently
   truncate; direct encoder callers get a clear failure instead of data loss.
4. Format aliases are canonicalised before limit lookup and encoder dispatch.
5. `--normalize-splits` may balance groups but never exceed the limit.
6. When a device limit causes an implicit split, `-o` is treated as a base
   pattern (`kit_01`, `kit_02`, ...) even without `-l`, so chunks never
   overwrite each other.

## Limit table

| Output | Key(s) | Limit | Reason |
| --- | --- | ---: | --- |
| WAV | `wav` | 0 | Cue markers, no hard cap |
| AIFF | `aif`, `aiff` | 0 | Marker chunk, no hard cap |
| CAF | `caf` | 0 | Marker chunks, no hard cap |
| OP-1 AIFF | `aif-op1` | 24 | OP-1 drum kit |
| OP-XY | `xy` | 24 | OP-XY drum kit |
| Ableton Move | `move` | 16 | 16 pads (MIDI 36..51) |
| PTI | `pti` | 48 | 48 slice slots |
| Octatrack | `ot` | 64 | 64 slice slots |
| Elektron multi-sample | `el` | 64 | Existing mapping limit |
| Digitakt II | `dt2pst` | 64 | 64 slice slots |
| Tonverk drum set | `eldrum` | 8 | 8 subtracks/pads |
| Synthstrom Deluge | `deluge` | 128 | 128 pad rows (`kMaxMIDIValue`) |
| 1010music Blackbox | `blackbox` | 128 | 128 slicer pad slots (`MAX_SLICES`) |
| 1010music Bento slicer | `bento` | 128 | 128 slicer pad slots (`MAX_SLICES`) |
| 1010music Bento kit | `bento-kit`, `bentokit` | 16 | 16 OneShots pads (2×8) |
| Renoise XRNI | `xrni` | 92 | MIDI 36..127 (92 notes) |
| Ableton Drum Rack | `adg` | 92 | MIDI 36..127 (92 notes) |
| Akai MPC modern | `xpm` | 128 | 128 pads |
| Akai MPC legacy | `pgm` | 64 | Banks A–D × 16 pads |
| Roland SP-404 MKII | `sp404`, `sp404mk2` | 160 | 10 banks × 16 pads |
| Reason NN-XT | `sxt`, `nnxt` | 104 | MIDI 24..127 (104 notes) |
| Bitwig multisample | `multisample`, `bw` | 104 | MIDI 24..127 |
| REX2 | `rx2` | 1024 | `rex2.kMaxSlices` reader safety cap |
| Ableton ADV/ALS | `adv`, `als`, `simpler` | 0 | Sample refs, no table |
| SFZ | `sfz` | 0 | Open mapping, no hard cap |
| Decent Sampler | `ds` | 0 | Open mapping, no hard cap |
| TX16W | `tx16w`, `txw` | 0 | Single-sample format; no slice map |
| Amiga 8SVX/16SV | `8svx`, `16sv` | 0 | Single-sample formats; no slice map |

Move also accepts the `ablpreset` and `ablpresetbundle` aliases; both
canonicalise to `move` before the limit lookup.

## Work items

- [x] Add `eldrum` reader/encoder.
- [x] Add Ableton Move `.ablpresetbundle` reader/encoder (16-pad limit).
- [x] Add Synthstrom Deluge kit XML reader/encoder (128-pad limit).
- [x] Add 1010music Blackbox slicer patch reader/encoder (128-slice limit).
- [x] Add 1010music Bento slicer (`bento`, 128 slices) and OneShots drum kit
  (`bento-kit`, 16 pads) encoders and reader support.
- [x] Make `.xml` reader dispatch content-based so Deluge and blackbox share
  the extension.
- [x] Add complete limit table and canonical alias resolver.
- [x] Remove silent truncation from PGM, SP-404, SXT, XRNI, XY, XPM.
- [x] Add multisample 104-slice guard.
- [x] Add tests for limits, aliases, and no-loss splitting.
- [x] Update README format matrix and per-format details.
- [x] Update CHANGELOG and AGENTS notes.

## Follow-ups / known caveats

- Limit numbers are based on chirashi's current mapping strategy. If a format
  later gains multi-sample-per-note or custom base-note support, revisit SXT
  and multisample limits.
- TX16W/8SVX/16SV are single-sample outputs: slices are not mapped.
- Hardware validation is still required for new Tonverk output on a real
  device. Structural tests cover mapping, WAV specs, and split counts.
