# chirashi

[![Go Reference](https://pkg.go.dev/badge/github.com/g-lok/chirashi.svg)](https://pkg.go.dev/github.com/g-lok/chirashi)
[![CI](https://github.com/g-lok/chirashi/actions/workflows/ci.yml/badge.svg)](https://github.com/g-lok/chirashi/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/g-lok/chirashi)](https://github.com/g-lok/chirashi/releases/latest)

![chirashi logo](assets/chirashi.png)

CLI tool for converting between sliced instrument formats used in hardware samplers and DAWs.

- **Cross-format** — convert between any supported input/output pair
- **Pure Go** — no external dependencies, no native SDKs required
- **REX/RX2/RCY** support via robust pure Go implementation (bit-perfect encoding)
- **Fault-tolerant batch conversion** — reports failed files and continues processing
- Mono downmix, resampling, slice limiting, BPM override, BPM filename prefix

## Table of Contents

- [Installation](#installation)
- [Quick start](#quick-start)
- [Flags](#flags)
- [BPM prefix](#bpm-prefix)
- [Supported formats](#supported-formats)
  - [Input formats](#input-formats)
  - [Output formats](#output-formats)
- [Format details](#format-details)
  - [WAV + cue markers](#wav--cue-markers)
  - [AIFF / AIFF-C](#aiff--aiff-c)
  - [CAF — Apple Loops](#caf--apple-loops)
  - [Ableton Live presets](#ableton-live-presets)
  - [Ableton Move kits](#ableton-move-kits)
  - [Synthstrom Deluge kits](#synthstrom-deluge-kits)
  - [1010music Blackbox & Bento](#1010music-blackbox--bento)
  - [Renoise XRNI](#renoise-xrni)
  - [Polyend Tracker (PTI)](#polyend-tracker-pti)
  - [Elektron Octatrack (OT)](#elektron-octatrack-ot)
  - [Teenage Engineering OP-1](#teenage-engineering-op-1)
  - [Teenage Engineering OP-XY (preset)](#teenage-engineering-op-xy-preset)
  - [Akai MPC Program (XPM)](#akai-mpc-program-xpm)
  - [Akai Legacy MPC Program (PGM)](#akai-legacy-mpc-program-pgm)
  - [Reason NN-XT Patch (SXT)](#reason-nn-xt-patch-sxt)
  - [Bitwig Studio Multisample](#bitwig-studio-multisample)
  - [Roland SP-404 MKII](#roland-sp-404-mkii)
  - [SFZ Mapping](#sfz-mapping)
  - [Decent Sampler](#decent-sampler)
  - [Elektron multi-sample (EL)](#elektron-multi-sample-el)
  - [Elektron Digitakt II (DT2PST)](#elektron-digitakt-ii-dt2pst)
  - [Yamaha TX16W](#yamaha-tx16w)
  - [Amiga IFF 8SVX / 16SV](#amiga-iff-8svx--16sv)
  - [ProTracker MOD](#protracker-mod)
  - [REX / RX2 / RCY](#rex--rx2--rcy)
- [Architecture](#architecture)
- [Building from source](#building-from-source)
- [Development](#development)
  - [Validation status](#validation-status)
  - [Release process](#release-process)
  - [Roadmap](#roadmap)
- [License](#license)

## Installation

### macOS / Linux (Homebrew)

```bash
brew install g-lok/tap/chirashi
```

### Windows (Scoop)

```powershell
scoop bucket add g-lok https://github.com/g-lok/scoop-bucket
scoop install chirashi
```

### Go toolchain (macOS, Linux, Windows)

Requires Go 1.26 or newer. The project has no CGo or external dependencies, so a
plain `go install` builds a fully working binary — including REX/RX2/RCY support.

```bash
go install github.com/g-lok/chirashi@latest
```

The binary is written to `$(go env GOPATH)/bin` (`%USERPROFILE%\go\bin` on Windows).
Make sure that directory is on your `PATH`:

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
```

To build a specific tag:

```bash
go install github.com/g-lok/chirashi@v1.10.0
```

### Manual install (GitHub Releases)

Download the latest release for your platform from the [releases page](https://github.com/g-lok/chirashi/releases).

```bash
# macOS — pick darwin-arm64 (Apple Silicon) or darwin-amd64 (Intel)
VERSION=v1.10.0
ARCH=arm64
curl -LO "https://github.com/g-lok/chirashi/releases/download/$VERSION/chirashi-$VERSION-darwin-$ARCH.tar.gz"
tar xzf "chirashi-$VERSION-darwin-$ARCH.tar.gz"
sudo install -m 755 "chirashi-$VERSION-darwin-$ARCH/chirashi" /usr/local/bin/chirashi
```

```bash
# Linux — pick linux-amd64 or linux-arm64
VERSION=v1.10.0
ARCH=amd64
curl -LO "https://github.com/g-lok/chirashi/releases/download/$VERSION/chirashi-$VERSION-linux-$ARCH.tar.gz"
tar xzf "chirashi-$VERSION-linux-$ARCH.tar.gz"
sudo install -m 755 "chirashi-$VERSION-linux-$ARCH/chirashi" /usr/local/bin/chirashi
```

```powershell
# Windows (PowerShell)
$VERSION = "v1.10.0"
Invoke-WebRequest -Uri "https://github.com/g-lok/chirashi/releases/download/$VERSION/chirashi-$VERSION-windows-amd64.zip" -OutFile chirashi.zip
Expand-Archive chirashi.zip -DestinationPath chirashi
$installDir = "$env:LOCALAPPDATA\Programs\chirashi"
New-Item -ItemType Directory -Force -Path $installDir
Move-Item "chirashi\chirashi-$VERSION-windows-amd64\*" $installDir -Force
$env:Path += ";$installDir"
[Environment]::SetEnvironmentVariable("Path", [Environment]::GetEnvironmentVariable("Path", "User") + ";$installDir", "User")
```

Verify checksums from `CHECKSUMS.txt` on the release.

## Quick start

```bash
chirashi [INPUT_FILES...] [flags]
```

Convert a Renoise XRNI to Polyend Tracker instrument:

```bash
chirashi kit.xrni -f pti -o pt_kit.pti
```

Convert anything to a Dirtywave M8-ready sliced WAV:

```bash
chirashi kit.pti -s 44100 -b 16 -e ./m8_output -f wav
```

Batch convert a directory of REX files to Ableton Drum Rack:

```bash
chirashi -d ./rex_files -e ./adg_output -f adg
```

Convert a REX2 to OP-XY preset (up to 24 slices):

```bash
chirashi loop.rx2 -l 24 -f xy -o xy_loop.preset.zip
```

Convert a REX2 to an Ableton Move drum kit (up to 16 pads):

```bash
chirashi loop.rx2 -f move -o move_kit.ablpresetbundle
```

Convert a REX2 to a Synthstrom Deluge kit (up to 128 pads):

```bash
chirashi loop.rx2 -f deluge -e ./deluge
```

Convert an Ableton Simpler preset to AIFF with slice markers:

```bash
chirashi simpler.adv -o output.aif
```

## Flags

| Flag                 | Short | Default    | Description                                                                                                                          |
| -------------------- | ----- | ---------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `--input-file`       | `-i`  | —          | Input file(s) (repeatable)                                                                                                           |
| `--input-dir`        | `-d`  | —          | Scan directory for input files                                                                                                       |
| `--output-file`      | `-o`  | —          | Output path (single input only)                                                                                                      |
| `--output-dir`       | `-e`  | —          | Output directory for batch                                                                                                           |
| `--format`           | `-f`  | `wav`      | Output format (see below)                                                                                                            |
| `--bit-rate`         | `-b`  | source     | Bit depth: 8, 16, or 24 (defaults to source depth when omitted)                                                                       |
| `--sample-rate`      | `-s`  | source     | Output sample rate in Hz (1k–1M). Auto-detects source rate if omitted.                                                               |
| `--mono`             | `-m`  | false      | Downmix to mono                                                                                                                      |
| `--mono-mode`        | —     | `sum`      | `sum`, `left`, `right`, `difference`, `dual-detect`                                                                                  |
| `--tempo`            | `-t`  | 0          | Override tempo in BPM (0 = use original, clamped to 20-450 range)                                                                    |
| `--bpm-prefix`       | —     | false      | Prepend BPM to filename (e.g. `128-Source.wav`). Sources: file metadata → filename patterns → `--tempo`. Ignored with `-o` (no `-l`) |
| `--slice-limit`      | `-l`  | 0          | Max slices per output file. Exceeding the limit splits output into multiple files (e.g. _01,_02). Combine with `--normalize-splits` to balance slice distribution and avoid small hanging remainder samples. |
| `--normalize-splits` | —     | false      | Balance slice distribution evenly across output file splits (requires `--slice-limit`). Prevents small hanging remainder samples.                                                        |
| `--no-slices`        | `-n`  | false      | Ignore slice markers, render plain output                                                                                                                                                |
| `--recursive`        | `-r`  | false      | Recurse subdirectories (preserves directory structure by default)                                                                    |
| `--flatten`          | —     | false      | Flatten subdirectories into output directory when recursing (requires `-r`)                                                          |
| `--quiet`            | `-q`  | false      | Suppress progress                                                                                                                    |
| `--verbose`          | `-v`  | false      | Debug output                                                                                                                         |
| `--category`         | `-c`  | `chirashi` | Folder tag for hardware (OP-1). Max 10 chars.                                                                                        |
| `--rex-sensitivity`  | —     | false      | Use REX2 adaptive transient detection instead of strict markers                                                                      |
| `--library-path`     | —     | —          | Ableton User Library path                                                                                                            |
| `--input-format`     | —     | auto       | Force input format (override auto-detect)                                                                                            |
| `--sample-path-mode` | —     | `relative` | Sample path style in XML (reserved)                                                                                                  |
| `--info`             | —     | false      | Read-only inspection: format metadata, audio properties, slice regions with timestamps                                               |
| `--dry-run`          | —     | false      | Simulate the conversion pipeline and print planned outputs without writing anything                                                  |
| `--json`             | —     | false      | Emit `--info` / `--dry-run` output as machine-parseable JSON                                                                          |

### BPM prefix

The `--bpm-prefix` flag prepends the detected BPM to output filenames (e.g., `128-SourceName.wav`).

**BPM resolution priority:**

1. File metadata `OriginalTempo` (REX, CAF Apple Loop)
2. File metadata `Tempo`
3. Filename patterns (`_NNNbpm` suffix anywhere in name, or `NNN` prefix)
4. `--tempo` CLI flag

**Conflict handling:** If `--tempo` is provided but differs from metadata BPM by more than 0.5, a warning is printed and metadata BPM is used for the prefix.

**Interaction with `-o` and `-l`:**

- `-o` without `-l`: prefix is skipped (single output file, path is exact)
- `-o` with `-l`: prefix is applied to each chunked output file

**Formatting:** BPM is formatted as integer (e.g., `128`) or 1-decimal float (e.g., `137.8`). Trailing `.0` is stripped.

```bash
# With --bpm-prefix, outputs "137-Winstons.wav"
chirashi "Winstons - Amen, Brother (ver.1).rx2" --bpm-prefix -o out.wav

# With --bpm-prefix and -l, outputs "128-kit_01.wav", "128-kit_02.wav", etc.
chirashi loop.rx2 --bpm-prefix -l 16 -e ./output -f wav
```

## Supported formats

### Input formats

| Format            | Extensions               | Platform | Notes                                                                                      |
| ----------------- | ------------------------ | -------- | ------------------------------------------------------------------------------------------ |
| REX2              | `.rx2`                   | All      | Pure Go parser and encoder (bit-perfect)                                                   |
| REX               | `.rex`                   | All      | Pure Go parser (legacy)                                                                    |
| RCY               | `.rcy`                   | All      | Pure Go parser (ReCycle document)                                                          |
| Renoise XRNI      | `.xrni`                  | All      | ZIP container, pure Go parser                                                              |
| Ableton Simpler   | `.adv`                   | All      | needs `--library-path` for sample resolution                                               |
| Ableton Drum Rack | `.adg`                   | All      | needs `--library-path`; 92 pads max, auto-splits                                           |
| Ableton Live Set  | `.als`                   | All      | needs `--library-path`                                                                     |
| Ableton Move      | `.ablpresetbundle`       | All      | ZIP drum kit (`Preset.ablpreset` + `BundleInfo.json` + `Samples/`)                        |
| Simpler (legacy)  | `.simpler`               | All      | alias for `.adv`                                                                           |
| Polyend Tracker   | `.pti`                   | All      | pure Go parser                                                                             |
| Octatrack         | `.ot`                    | All      | reads `.ot` sidecar + companion `.wav`                                                     |
| Elektron Tonverk  | `.eldrum`                | All      | reads drum-set TOML + companion WAVs from same folder                                     |
| Synthstrom Deluge | `.XML`                   | All      | reads kit XML + referenced WAVs from `SAMPLES/`                                           |
| 1010music Blackbox / Bento | `.xml`             | All      | reads slicer/shredder/one-shot/multisample presets (legacy + blackbox 2 / Bento) + companion WAVs |
| Akai MPC          | `.xpm`                   | All      | reads drum/keygroup XML + companion WAVs; honours pad trim points                         |
| OP-XY             | `.xy`                    | All      | ZIP container (patch.json + per-slice WAVs)                                                |
| Bitwig Studio     | `.multisample`          | All      | ZIP container (multisample.xml + WAVs)                                                     |
| Akai Legacy MPC   | `.pgm`                   | All      | reads MPC 1000/500/2500 drum programs (PGM)                |
| Reason NN-XT      | `.sxt`                   | All      | reads Reason NN-XT sampler patches (SXT)                   |
| WAV               | `.wav`                   | All      | reads cue markers for slices; supports `WAVE_FORMAT_EXTENSIBLE` (65534) and IEEE Float (3) |
| AIFF              | `.aif`, `.aiff`          | All      | reads MARK chunk for slices                                                                |
| Apple CAF         | `.caf`                   | All      | Apple Loop format, reads beat markers for slices                                           |
| Yamaha TX16W      | `.w01`..`.w32`, `.txw`   | All      | 12-bit packed mono PCM (Typhoon OS)                                                        |
| Amiga IFF         | `.8svx`, `.16sv`, `.iff` | All      | classic Amiga 8-bit/16-bit mono                                                            |
| ProTracker MOD    | `.mod`                   | All      | extracts all embedded 8-bit samples                                                        |

See [docs/validation-status.md](docs/validation-status.md) for which formats have
real-file or hardware verification.

### Output formats

| Format                | Flag      | Extension              | Device Limit | Notes                                                 |
| --------------------- | --------- | ---------------------- | ------------ | ----------------------------------------------------- |
| WAV                   | `wav`     | `.wav`                 | —            | Sliced WAV with cue markers (Dirtywave M8-compatible) |
| AIFF                  | `aif`     | `.aif`                 | —            | IFF format with MARK chunk                            |
| AIFF (.aiff)          | `aiff`    | `.aiff`                | —            | Same as `aif`, different extension                    |
| OP-1 AIFF             | `aif-op1` | `.aif`                 | 24 slices    | TE OP-1 drum kit with APPL metadata                   |
| Renoise XRNI          | `xrni`    | `.xrni`                | 92           | ZIP with Instrument.xml + PCM WAV; notes 36..127      |
| Polyend Tracker       | `pti`     | `.pti`                 | 48           | Embedded PCM, auto-splits if >48                      |
| Octatrack             | `ot`      | `.ot` + `.wav`         | 64           | Sidecar + companion WAV                               |
| OP-XY preset          | `xy`              | `.preset.zip`          | 24           | ZIP with patch.json + per-slice WAVs                  |
| Bitwig Studio         | `multisample` / `bw` | `.multisample`         | 104          | Open ZIP format with multisample.xml + WAVs           |
| Roland SP-404 MKII    | `sp404` / `sp404mk2` | Directory              | 160 pads     | SD-card ready ROLAND/SP-404MK2/IMPORT layout + 48kHz WAVs |
| SFZ mapping           | `sfz`             | `.sfz` + `.wav`        | —            | Plain WAV + .sfz sidecar (open standard)              |
| Decent Sampler        | `ds`      | `.dspreset` + `.wav`   | —            | Plain WAV + .dspreset sidecar (free sampler)          |
| Akai MPC program      | `xpm`     | `.xpm` + `.wav`        | 128          | Modern XML program; drum + keygroup reader            |
| Akai Legacy MPC       | `pgm`             | `.pgm` + `.wav`        | 64 pads      | Binary program for MPC 1000/500/2500                  |
| Reason NN-XT          | `sxt` / `nnxt`    | `.sxt` + `.wav`        | 104 notes    | IFF/FORM binary patch for Reason NN-XT                |
| Elektron multi-sample | `el`      | `_slices.txt` + `.wav` | 64           | TOML-like config; single shared WAV with trim points  |
| Elektron Tonverk      | `eldrum`  | `.eldrum` + WAVs       | 8 pads       | Drum-set folder: 48kHz/24-bit mono, fixed pitches      |
| Digitakt II           | `dt2pst`  | `.dt2pst`              | 64           | ZIP with manifest.json + WAV + binary preset          |
| Yamaha TX16W          | `tx16w`   | `.txw`                 | —            | 12-bit mono (Typhoon OS)                              |
| Amiga 8SVX            | `8svx`    | `.8svx`                | —            | classic Amiga 8-bit mono                              |
| Amiga 16SV            | `16sv`    | `.16sv`                | —            | 16-bit big-endian mono                                |
| Apple Loop CAF        | `caf`     | `.caf`                 | —            | 44100 Hz only; Apple Loop UUID metadata               |
| Ableton ADV           | `adv`     | `.adv` + `.wav`        | —            | Simpler XML preset + per-slice WAVs                   |
| Ableton ALS           | `als`     | `.als` + `.wav`        | —            | Live Set XML + per-slice WAVs                         |
| Ableton ADG           | `adg`     | `.adg` + WAVs          | 92           | Drum Rack XML + per-pad WAVs; notes 36..127           |
| Ableton Move          | `move`    | `.ablpresetbundle`     | 16 pads      | ZIP drum kit: 44.1kHz/16-bit, notes 36..51            |
| Synthstrom Deluge     | `deluge`  | `KITS/*.XML` + WAVs   | 128 pads     | Kit XML + `SAMPLES/<kit>/` WAVs; 44.1kHz/16-bit       |
| 1010music Blackbox    | `blackbox` | `UserPatches/Slicer/<name>/patch.xml` + WAV | 128 slices | Slicer patch + shared WAV; 48kHz/24-bit       |
| 1010music Bento       | `bento`    | `UserPatches/Slicer/<name>/patch.xml` + WAV | 128 slices | Slicer patch + shared WAV; 18-char folder cap |
| 1010music Bento kit   | `bento-kit` | `UserPatches/OneShots/<name>/patch.xml` + WAVs | 16 pads | OneShots drum kit (`samtrack`) + per-pad WAVs |
| REX2                  | `rx2`     | `.rx2`                 | 1024         | Pure Go encoder; bit-perfect bitstream                |

## Format details

### WAV + cue markers

Standard PCM WAV reader and writer with full support for high-precision and multi-channel formats.

- **`WAVE_FORMAT_EXTENSIBLE` (65534)**: Full support for reading extensible WAV headers, automatically detecting underlying PCM or IEEE Float subformats via GUID.
- **IEEE Float (3)**: Supports reading 32-bit and 64-bit floating-point audio.
- **Cue Markers**: Default `wav` output produces a single WAV with optional `cue` and `adtl` chunks when the input has slice markers. Tailored for **Dirtywave M8** — a strict WAV parser that rejects unexpected chunks after `data`:
  - Written in one sequential pass with pre-computed offsets
  - Only `fmt`, optional `cue` / `adtl`, and `data` chunks
  - **No** `LIST`/`INFO` chunks (M8 doesn't handle them)
  - `dwChunkStart` / `dwBlockStart` = 0, `fccChunk` = `"data"`, `dwSampleOffset` = frame index
  - Other DAWs (Ableton, Logic, Reaper) load the same WAV fine

```bash
chirashi loop.rx2 -o sliced.wav    # WAV with M8-compatible cue markers
chirashi high_res.wav -b 16 -o 16bit.wav # Downsample extensible/float to 16-bit PCM
```

### AIFF / AIFF-C

Standard IFF-based AIFF with 16-bit big-endian PCM. Writes `COMM` (sample rate, channels, bit depth), `SSND` (audio data), and `MARK` (slice points with Pascal-style string labels). The `MARK` chunk follows the IFF specification exactly — Pascal strings (1-byte length prefix, pad to even). Works in Logic Pro, Ableton Live, and most DAWs.

Two flags: `-f aif` (`.aif` extension) and `-f aiff` (`.aiff` extension). Same format, different extension.

### CAF — Apple Loops

Core Audio Format (`.caf`) with Apple Loop UUID metadata. Designed for **Logic Pro** and **GarageBand**, which detect slice markers from the embedded `appleLoopBeatMarkers` UUID chunk, and tempo/time-signature from the `appleLoopMeta` UUID chunk.

- **44100 Hz only** — Apple Loop format requires this sample rate
- Writes `lpcm` (linear PCM) audio — not ALAC (Apple Lossless), since ALAC encoding requires `afconvert` on macOS
- Beat count derived from `slice count × 60 / (total frames / sample rate)`
- Also writes `info` chunk with genre/subcategory metadata

```bash
chirashi loop.rx2 -s 44100 -f caf -o loop.caf   # Apple Loop for Logic/GarageBand
```

### Ableton Live presets

Ableton presets (`.adv` Simpler, `.adg` Drum Rack, `.als` Live Set) are XML wrappers (gzip-compressed) that reference external WAV samples.

**Input (reading):** Use `--library-path` to point chirashi at your Ableton User Library. Search order:

1. Exact path in the preset (if absolute and exists)
2. `<library-path>/<original-path>`
3. `<library-path>/Samples/Imported/<sample-basename>`
4. `<library-path>/Samples/<sample-basename>`

Without `--library-path`, only the exact path in the preset is tried.

```bash
chirashi simpler.adv --library-path ~/Music/Ableton/User\ Library -o out.wav
```

**Output (writing):** Produces a directory layout matching Ableton's convention. `--sample-path-mode` is reserved for future use — output always uses relative paths.

```
output/
├── kit.adv                # Simpler XML preset
├── kit.als                # or Live Set XML preset
├── kit.wav                # single-slice sample
└── Samples/
    └── Imported/
        └── kit_01.wav     # multi-slice samples
```

**ADG specifics:**

- Up to 92 pads per file, assigned starting at MIDI note 36 (C2) through 127
- Inputs with >92 slices auto-split into multiple `.adg` files
- `-l` requests a smaller chunk size (e.g. `-l 64` = 64 pads per file)
- With `--normalize-splits`, output is balanced across the effective chunk count

### Ableton Move kits

Move drum kits are ZIP archives (`.ablpresetbundle`) containing a preset JSON
document, a provenance manifest, and one WAV per pad:

```
KitName.ablpresetbundle
├── Preset.ablpreset      # instrumentRack -> drumRack -> drumCell pads
├── BundleInfo.json       # originalSampleUris manifest
└── Samples/
    ├── slice01.wav
    └── ...
```

- **16 pads only** — pads map to MIDI notes `36..51` in order. Inputs with
  more than 16 slices auto-split into multiple bundles. Nothing is truncated.
- **Device audio spec** — WAVs are forced to **44.1 kHz, 16-bit PCM**. Mono
  and stereo are preserved. `--sample-rate` and `--bit-rate` cannot override
  these requirements.
- **Pad envelope** — each `drumCell` uses the 43-parameter default block from
  Move schema 1.8.3. `Voice_Envelope_Hold` is set per pad to the slice
  duration plus 0.1 s so the tail is not cut short.
- **`-o` behaviour** — `-o out/kit.ablpresetbundle` writes exactly that file
  when no split is needed. When the 16-pad limit forces a split, the path is
  treated as a base name (`kit_01.ablpresetbundle`, `kit_02...`).
- **Reading** — a `.ablpresetbundle` input opens the ZIP, parses pad
  `sampleUri` references, and loads each WAV. Pads are sorted by
  `receivingNote` so round-trips keep grid order.
- **Validation** — encoder and reader have structural and round-trip tests.
  The format was reverse-engineered from working bundles and third-party
  tools. Real Ableton Move import is still pending (evidence level E1).

```bash
chirashi break.rx2 -f move -e ./move-kits              # auto-split every 16 slices
chirashi break.wav -f move -o ./move-kits/break.ablpresetbundle
chirashi break.ablpresetbundle -f wav -o break.wav     # read a Move kit back
```

### Synthstrom Deluge kits

Deluge drum kits are a single XML preset under `KITS/` plus one WAV per pad
under `SAMPLES/`:

```
out/
├── KITS/
│   └── KitName.XML
└── SAMPLES/
    └── KitName/
        ├── slice01.wav
        └── ...
```

- **128 pads** — every `soundSources/sound` becomes one pad in kit order.
  Inputs with more than 128 slices auto-split into multiple kits
  (`KitName_01.XML`, `KitName_02.XML`, ...). Nothing is truncated.
- **Device audio spec** — WAVs are forced to **44.1 kHz, 16-bit PCM**. The
  Deluge accepts mono and stereo, and both are preserved. `--sample-rate` and
  `--bit-rate` cannot override these requirements.
- **Pad playback** — each pad uses `osc1 type="sample"`, `loopMode="1"` (ONCE),
  and an end position equal to the slice frame count, so a pad tap plays the
  whole slice. Every sound also carries a `defaultParams` block; the firmware
  needs it to build a ParamManager, otherwise the kit loads as `FILE_CORRUPTED`.
- **`-o` behaviour** — `-o out/kit.XML` creates `out/KITS/kit.XML` plus
  `out/SAMPLES/kit/slice01.wav`. When the 128-pad limit forces a split, the
  path becomes a base pattern (`kit_01.XML`, `kit_02.XML`, ...).
- **SD card layout** — copy the generated `KITS/` and `SAMPLES/` trees to the
  root of the Deluge SD card. Kit sample references are stored as
  `SAMPLES/<kit>/<file>.wav`.
- **Reading** — an `.XML` input is parsed as a Deluge kit. Sample `fileName`
  references are resolved against the SD-card root, the kit directory, and the
  firmware's alternate flattened layout. Pads stay in `soundSources` order.
- **Validation** — encoder and reader have structural and round-trip tests.
  The format was derived from the open-source Deluge firmware loader. Real
  Deluge import is still pending (evidence level E1).

```bash
chirashi break.rx2 -f deluge -e ./deluge              # auto-split every 128 slices
chirashi break.wav -f deluge -o ./deluge/break.XML
chirashi break.XML -f wav -o break.wav                # read a Deluge kit back
```

### 1010music Blackbox & Bento

Blackbox 2 and Bento share the `<session version="1">` `patch.xml` format under
the device's `UserPatches/` tree:

```text
out/
└── UserPatches/
    ├── Slicer/
    │   └── PatchName/
    │       ├── patch.xml
    │       └── PatchName.wav
    └── OneShots/
        └── KitName/
            ├── patch.xml
            ├── slice01.wav
            └── ...
```

- **Slicer (`-f blackbox`, `-f bento`, 128 slices)** — writes one shared WAV
  plus frame-accurate `<slice pos="..."/>` entries in
  `UserPatches/Slicer/<name>/patch.xml` (`track type="slicertrack"` with
  `noteseq`, `slicer`, and `samasst` cells). Inputs over 128 slices auto-split
  into multiple patches (`_01`, `_02`, ...). Bento firmware 1.3 only triggers
  the first 56 slices from its own pads (92 from an external controller), but
  the patch format still stores all 128.
- **OneShots drum kit (`-f bento-kit`, 16 pads)** — writes up to 16 pre-chopped
  pad WAVs (`slice01.wav`..`slice16.wav`) in
  `UserPatches/OneShots/<name>/patch.xml` (`track type="samtrack"` with one
  `saminst` + `samasst` pair per pad addressed by `celldisppos` `0..15`,
  followed by `noteseq`). Each pad gets independent pitch, envelope, filter, and
  choke parameters on hardware. Inputs over 16 slices auto-split into multiple
  16-pad kits.
- **Bento hardware naming quirks** — `-f bento` and `-f bento-kit` strip
  periods and cap folder names at **18 characters** (`bentoNameLimit = 18`),
  because the Bento patch browser truncates folder names at the first `.` and
  clips display rows past 18 characters.
- **Device audio spec** — WAVs are forced to **48 kHz, 24-bit PCM**.
  Mono and stereo are both accepted and preserved. `--sample-rate` and
  `--bit-rate` cannot override these requirements.
- **Reading** — all dialects are accepted:
  - legacy `Presets/<name>/preset.xml` with flat `<cell type="sample">` /
    `<cell type="asset">` entries (blackbox 1.x, tangerine, bitbox);
  - blackbox 2 / Bento `UserPatches/<type>/<name>/patch.xml` with `<track>`
    (`slicertrack`, `granslicertrack` Shredder, `samtrack` OneShots,
    `multisamtrack` SampInst) and `saminst`/`samasst` cells.
  Slicer/Shredder tracks become one slice per `<slice pos>`; OneShots tracks
  sort pads by `celldisppos` (`0..15`) and return one slice per pad; multisample
  zones trim by `samstart`/`samlen`.
- **Validation** — the `OneShots` `samtrack` schema and Bento naming rules are
  verified against `blablack/patch-press` (checked against `bento1.bin` firmware
  and the factory patch bank), `nightanvil/blackbook`, and ConvertWithMoss. The
  Bento `Slicer` output reuses the blackbox 2 `slicertrack` schema and still
  needs a real hardware import. Evidence level E1.

```bash
chirashi break.rx2 -f blackbox -e ./blackbox            # 128-slice Slicer patch
chirashi break.rx2 -f bento -e ./bento                  # 128-slice Bento Slicer patch (<=18-char folder)
chirashi drums.rx2 -f bento-kit -e ./bento              # 16-pad Bento OneShots drum kit
chirashi ./bento/UserPatches/OneShots/drums/patch.xml -f wav -o drums.wav
```

### Renoise XRNI

ZIP container with `Instrument.xml` + sample WAV(s). The XML contains `<SliceMarker>` elements for slice positions. Reads multi-sample instruments and exports all slices with their markers. Writes a single ZIP with embedded PCM.

- **Centralized WAV Support**: Supports all WAV subtypes (PCM, Float, Extensible) embedded in the instrument container.
- **Limits**: 92 max slices per file (aliases mapped from MIDI 36..127).

### Polyend Tracker (PTI)

Binary format with 392-byte header + embedded PCM. Slice positions are encoded as 16-bit ratios (0–65535) in a 48-entry table at offset 280, representing the position of each slice as a fraction of total sample length.

No hard slice limit — the PTI format supports up to 48 slice slots. Single-slice files use playback mode 0; multi-slice use mode 2.

### Elektron Octatrack (OT)

Two-file output: a `.wav` companion (standard WAV with cue markers) and a `.ot` sidecar containing slice boundary positions. The sidecar uses `FORM DPS1` IFF-style structure with 64 slice slots, each storing start/end byte offsets and loop flags.

**Input:** Requires both `.ot` and companion `.wav`. chirashi looks for a same-named `.wav` next to the `.ot` file.

- **Advanced WAV Detection**: Companion WAV reader now supports high-precision extensible and floating-point formats.
- **Limits**: 64 max slices per file.

### Teenage Engineering OP-1

AIFF-based format (`.aif`) with an `APPL` chunk containing OP-1-specific JSON metadata. The JSON encodes drum kit parameters: volume, pan, pitch, start/end positions, play modes, and per-slice envelope settings for up to 24 slices.

Uses 16-bit big-endian PCM (same as AIFF). The `COMM` chunk uses standard 80-bit extended float sample rate encoding.

**Limits:** 24 max slices (OP-1 drum kit limit).

```bash
chirashi loop.rx2 -f aif-op1 -o op1_kit.aif   # OP-1 drum kit
```

### Teenage Engineering OP-XY (preset)

ZIP container (`.preset.zip`) with `patch.json` + per-slice WAV files. The JSON encodes region parameters: sample start/end, pitch, gain, pan, fade in/out, and play mode. Each slice is stored as its own WAV file within the ZIP.

**Limits:** 24 max slices (OP-XY drum kit limit).

```bash
chirashi loop.rx2 -l 24 -f xy -o xy_kit.preset.zip
```

### Akai MPC Program (XPM)

Modern XML-based drum programs (`.xpm`) for **MPC Live, One, X, and Force**. Maps up to 128 slices to Pads/Instruments. Designed for high-speed hardware workflows.

- Produces `.xpm` sidecar + companion `.wav`
- Maps slice points directly to MPC pad start/end parameters
- Compatible with MPC Software 2.11+ and standalone OS
- **Reader** — parses both drum (`type="Drum"`) and keygroup
  (`type="Keygroup"`) programs, loads the companion WAVs, and trims each
  `SampleStart`/`SampleEnd` region into one slice per active layer. Sample names
  without an extension resolve to `.wav`/`.WAV` case-insensitively.
- Overlapping pads that chop the same WAV into regions are reconstructed as
  separate slices.

```bash
chirashi loop.rx2 -f xpm -o mpc_kit.xpm
chirashi mpc_kit.xpm -f wav -o rebuilt.wav
```

### Akai Legacy MPC Program (PGM)

Binary drum program format (`.pgm`) for legacy hardware samplers including the **MPC 1000, MPC 500, and MPC 2500**. Maps up to 64 slices across Banks A–D (16 pads × 4 banks).

- **Chromatic Pad Mapping**: Maps slices to pads in chromatic order starting at MIDI Note 36 (A01 = C2)
- **Sidecar Format**: Produces a `.pgm` binary program file + companion WAV samples
- **Auto-Splitting**: Inputs exceeding 64 slices auto-split into sequential `.pgm` program files

```bash
chirashi loop.rx2 -f pgm -o mpc1k_kit.pgm
```

### Reason NN-XT Patch (SXT)

Binary sampler patch format (`.sxt`) for Reason Studios' **NN-XT Advanced Sampler**. Maps up to 104 slices sequentially across keyboard zones (MIDI 24..127).

- **Sequential Zone Mapping**: Maps slices to keyboard zones starting at MIDI Note 24 (C1)
- **Sidecar Format**: Produces a `.sxt` binary patch file + companion WAV audio samples
- **Supported Flags**: `-f sxt` or `-f nnxt`

```bash
chirashi loop.rx2 -f sxt -o patch.sxt
```

### Bitwig Studio Multisample

The **Bitwig `.multisample`** format is an open specification developed by Bitwig & PreSonus. It is a ZIP container containing `multisample.xml` and uncompressed PCM audio files for streaming sample playback in Bitwig Studio.

- Open specification (`bitwig/multisample`)
- Maps slices sequentially across key zones starting at C1 (note 24), up to 104 zones (MIDI 24..127)
- Stores uncompressed WAV audio inside the ZIP archive for instant streaming
- Inputs with >104 slices auto-split into multiple `.multisample` files
- Supported flags: `-f multisample` or `-f bw`

```bash
chirashi loop.rx2 -f multisample -o kit.multisample
```

### Roland SP-404 MKII

The **Roland SP-404 MKII** format produces an SD-card ready directory structure (`ROLAND/SP-404MK2/IMPORT/`) populated with 48,000 Hz 16-bit linear PCM WAV files mapped across Banks A–J (16 pads × 10 banks = 160 pads per project).

- **Hardware Native**: Automatically resamples audio to 48,000 Hz 16-bit linear PCM
- **Pad Mapping**: Prefixes files with bank pad codes (`A01_`, `A02_` ... `J16_`)
- **Auto-Splitting**: Inputs exceeding 160 slices auto-split into sequential project directories
- **Supported Flags**: `-f sp404` or `-f sp404mk2`

```bash
chirashi loop.rx2 -f sp404 -e ./sdcard
```

### SFZ Mapping

The **SFZ** format is an open standard for instrument mapping. chirashi produces a plain WAV file containing all audio data, with a `.sfz` sidecar that defines slice regions using `offset` and `end` opcodes.

- Preserves original audio in a single file
- Widely supported by free and commercial samplers
- Ideal for high-fidelity archival of sliced loops

```bash
chirashi loop.rx2 -f sfz -o mapping.sfz
```

### Decent Sampler

XML-based preset format (`.dspreset`) for the free **Decent Sampler** plugin. Maps regions using standard XML attributes.

- Produces `.dspreset` file + companion `.wav`
- Cross-platform support (iOS, Windows, Mac, Linux)

```bash
chirashi loop.rx2 -f ds -o decent_kit.dspreset
```

### Elektron multi-sample (EL)

Two-file output: a `.wav` companion and a `_slices.txt` configuration file. The
text format (TOML-like) defines key-zones, velocity layers, and sample slot
mappings. Each slice is assigned to a sequential MIDI note starting at C1
(note 24).

All sample slots reference the one companion WAV and use `trim-start` /
`trim-end` (exclusive) to select the slice region. This is Tonverk's
single-file multi-sample mode, so the mapping never points at per-slice WAVs
that were not written.

**Limits:** 64 max slices.

```toml
# ELEKTRON MULTI-SAMPLE MAPPING FORMAT
version = 0
name = 'chirashi'

[[key-zones]]
pitch = 24
key-center = 24.0

[[key-zones.velocity-layers]]
velocity = 0.49411765
strategy = 'Forward'

[[key-zones.velocity-layers.sample-slots]]
sample = 'chirashi.wav'
trim-start = 0
trim-end = 22050
```

### Elektron Tonverk drum set (ELDRUM)

Tonverk drum sets use the `.eldrum` TOML mapping format plus one WAV per
subtrack. A kit is a directory, not a single file:

```
KitName/
├── KitName.eldrum
├── 01.wav
├── 02.wav
└── ...
```

- **8 pads only** — pitches are fixed to `60, 62, 64, 65, 67, 69, 71, 72`.
  Inputs with more than 8 slices are auto-split into multiple kit folders.
  Nothing is truncated.
- **Device audio spec** — every WAV is forced to **48 kHz, 24-bit, mono**.
  `--sample-rate`, `--bit-rate`, and `--mono` cannot override these device
  requirements.
- **Kit names** — sanitised and truncated to **16 characters**, matching
  Tonverk Kit Forge. The folder, mapping file, and `name` field all use the
  same name.
- **`-o` behaviour** — `-o out/kit.eldrum` creates `out/kit/kit.eldrum` plus
  the WAVs. With `-e out`, the source name becomes the kit folder name.
- **SD card layout** — copy the generated kit folder into
  `User/Drum Sets/` on the Tonverk SD card.
- **Reading** — a `.eldrum` input loads every referenced WAV relative to the
  mapping file. `sample` paths are resolved against the kit folder; a
  basename fallback handles mappings written with absolute or nested paths.
- **Out of scope** — `.elmulti` multisample mapping is not part of this format yet.
- **Validation** — encoder and reader have structural and round-trip tests.
  Real Tonverk hardware validation is still pending for this release
  candidate.

```bash
chirashi loop.rx2 -f eldrum -e ./drum-sets          # auto-split into 8-pad kits
chirashi loop.wav -f eldrum -o ./drum-sets/kit.eldrum
chirashi kit.eldrum -f wav -o kit.wav               # read Tonverk kit back
```

### Elektron Digitakt II (DT2PST)

ZIP container (`.dt2pst`) with `manifest.json` + sample WAV + binary preset. Slice positions are embedded in the binary preset as 8-byte entries (`0x00 0x22 <uint32 LE position> 0x00 0x08`). The manifest stores the WAV path, payload name, and CRC32 hash of the PCM audio.

**Limits:** 64 max slices. Payload name limited to 12 characters.

```bash
chirashi loop.rx2 -f dt2pst -o kit.dt2pst
```

### Yamaha TX16W

Hardware sample format for the Yamaha TX16W sampler (Typhoon OS).

- **12-bit Mono**: Hardware strictly uses 12-bit packed PCM (3 bytes per sample pair).
- **Supported Rates**: Clamps to nearest hardware rate: 16.6 kHz, 33.3 kHz, or 50 kHz.
- **Extensions**: Supports `.w01`..`.w32` and `.txw` files.
- **Automatic Downmix**: Inputs are automatically converted to mono and resampled to the closest hardware rate when using `-f tx16w`.

```bash
chirashi loop.rx2 -f tx16w -o KICK.txw
```

### Amiga IFF 8SVX / 16SV

Classic Amiga Interchange File Format (IFF) audio, compatible with **Amigo Sampler** and retro hardware.

- **8SVX**: 8-bit signed mono PCM.
- **16SV**: 16-bit big-endian mono PCM.
- **Loop Support**: Preserves one-shot and repeat length parameters from the `VHDR` chunk.
- **Extensions**: `.8svx`, `.16sv`, and `.iff`.

```bash
chirashi sample.wav -f 8svx -o AMIGA.8svx
```

### ProTracker MOD

Input-only reader for extracting samples from classic Amiga ProTracker modules.

- **Sample Extraction**: Automatically extracts all embedded 8-bit samples (up to 31 slots).
- **Clean Audio**: Strips tracker sequence data, effects, and transpositions to produce clean individual samples.
- **Batch Ready**: Best used with `-e` to export all module samples to a directory.

```bash
chirashi music.mod -f wav -e ./extracted_samples
```

### REX / RX2 / RCY

REX formats are parsed entirely in pure Go (`internal/engine/rex2/`). No external SDK required.

- **Full support** — no native SDK dependencies (write enabled)
- Reads slice markers, tempo, sample rate, bit depth, and creator metadata
- Supports 8/16/24/32-bit audio, mono and stereo

#### How the REX decoder works

The `rex2/` package implements a complete REX2 parser and encoder in pure Go:

1. **IFF chunk parsing**: REX2 is an IFF-based format. The decoder reads chunks sequentially:
   - `CAT REX2` — file container
   - `HEAD` — file header with format version and internal checksums
   - `CREI` — creator info (name, copyright, URL, email, and free text)
   - `TRSH` — transient sensitivity, decay, and freeze settings
   - `SINF` — sample info (channels, sample rate, bit depth, total frames, loop points)
   - `GLOB` — global data (BPM, time signature, grid, analysis sensitivity, gate sensitivity)
   - `SLCE` — slice table (sample start, sample length, PPQ positions, and visibility flags)
   - `SDAT` / `DWOP` — compressed audio data

2. **DWOP compression**: The audio data uses a proprietary DPCM (differential pulse-code modulation) scheme with variable-length bit stuffing:
   - **Predictor State**: Decodes samples using a 4-state predictor machine.
   - **Stereo Coupling**: Stereo frames are encoded as `Left` followed by a `Delta` channel.
   - **Bit-Perfect Symmetry**: The encoder exactly inverts the decoder's predictor logic to achieve bit-parity with files produced by the original SDK.
   - **Word Alignment**: SDAT payloads are zero-padded to 32-bit boundaries to ensure compatibility with strict REX parsers.

3. **Slice filtering**: REX2 files often contain many more "potential" slices than are visible in a DAW. chirashi applies analysis sensitivity and gate logic to determine visible boundaries:
   - **Analysis Sensitivity**: Filters slices based on the "Visible Range" threshold stored in the file.
   - **Gate Sensitivity**: Calculates minimum slice lengths to prevent "machine gun" triggers on noisy transients.
   - **Visibility Flags**: Respects manual "Muted" and "Locked" states from ReCycle.

4. **Robustness**:
   - **Header Guard**: Explicitly detects `<!DOCTYPE html>` to identify failed web downloads.
   - **Fault Tolerance**: Batch mode continues processing remaining files if one is corrupt.
   - **REX1 detection**: Detects legacy `CAT REX\x01` files (read-only; write support not planned).

```bash
chirashi loop.rx2 -s 44100 -b 16 -o loop.wav      # REX2 → WAV
chirashi loop.rex -f pti -o rex_kit.pti            # REX → Polyend Tracker
```

**Note:** REX2 output is fully enabled. The encoder produces a bit-perfect bitstream that matches original SDK output and passes ReCycle validation.

## Architecture

```
                   ┌─────────────────┐
                   │   cmd/root.go   │  CLI flags, validation
                   └────────┬────────┘
                            │
                   ┌────────▼────────┐
                   │ internal/engine │  Go pipeline
                   │   runner.go     │
                   └────────┬────────┘
                            │
         ┌──────────────────┼──────────────────┐
         │                  │                  │
   ┌─────▼──────┐   ┌──────▼──────┐   ┌───────▼──────┐
   │ reader_*.go│   │    bridge    │   │encoder_*.go │
   │            │   │  (rex2.go)  │   │             │
   │  .xrni     │   │             │   │   .wav      │
   │  .adv      │   │  DecodeREX2 │   │   .aif      │
   │  .adg      │   │  EncodeREX2 │   │   .aiff     │
   │  .als      │   │             │   │   .caf      │
   │  .aif      │   │             │   │   .aif-op1  │
   │  .caf      │   └─────────────┘   │   .pti      │
   │  .wav      │                     │   .ot       │
   │  .pti      │                     │   .xy       │
   │  .ot       │                     │   .el       │
   │  .xy       │                     │   .dt2pst   │
   │  .dt2pst   │                     │   .eldrum   │
   │  .eldrum   │                     │   .xrni     │
   │  .rex*     │                     │   .adv      │
   │  .rx2      │                     │   .als      │
   │  .rcy      │                     │   .adg      │
   └────────────┘                     └─────────────┘

   * .rex/.rx2/.rcy handled by internal/engine/rex2/ package
```

- **cmd/root.go** — cobra CLI, flag validation, pipeline orchestration
- **internal/engine/runner.go** — converts one file at a time, manages concurrency
- **internal/engine/reader_*.go** — format-specific input parsers (pure Go)
- **internal/engine/rex2/** — pure Go REX2 parser and encoder (DWOP compression)
- **internal/engine/encoder_*.go** — format-specific output writers
- **internal/engine/bridge.go** — converts `rex2` package types to/from `SliceExtraction`

## Building from source

```bash
git clone https://github.com/g-lok/chirashi.git
cd chirashi
go build -o chirashi .
```

Or install straight into `$(go env GOPATH)/bin` without cloning:

```bash
go install github.com/g-lok/chirashi@latest
```

No external dependencies. Builds on macOS, Linux, and Windows with `CGO_ENABLED=0`.

### Test

```bash
go test ./...
```

## Development

```bash
go build -o chirashi .   # build binary
go test ./...            # run test suite
```

### Test data

Test fixtures live in `tests/testdata/` (optional). When absent, helpers fall back to the real-world files in `samples/` (XRNI, RX2, OT, DT2PST, Ableton kit). Checksums and a provenance/licensing warning are in `samples/README.md`. Reference PCM data from the original REX SDK lives in `tests/testdata/Slice_*.txt` when available.

### Validation status

Most formats target hardware or software that is not available in this
repository. See [docs/validation-status.md](docs/validation-status.md) for the
evidence level of every format and how to validate without hardware.

### Release process

See [docs/release-process.md](docs/release-process.md) for the jj-based release
candidate and final release workflow.

### Roadmap

See [docs/roadmap.md](docs/roadmap.md) for ranked next formats (Akai MPC
Sample) and deferred fixes.

### Adding a new output format

1. Add `encoder_<format>.go` with `Encode<Format>(w, extraction, cfg) error`
2. Register format in `runner.go` (`writeOutputFiles` switch)
3. Add CLI flag value in `cmd/root.go` (`outputFormat` choices)
4. Add tests in `tests/encoder_format_test.go` and `internal/engine/encoder_output_test.go`

### Adding a new input format

1. Add `reader_<format>.go` implementing the `InputReader` interface
2. Register in `reader.go` (`RegisterReader`)
3. Add extension mapping in `runner.go` (`inputExtensions`)
4. Add tests in `tests/reader_test.go`

## License

chirashi is licensed under the terms in `LICENSE`.
