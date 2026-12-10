# Release process

chirashi is released by pushing a `v*` tag. The tag triggers
`.github/workflows/release.yml`, which cross-compiles every platform, packages
archives, writes `CHECKSUMS.txt`, and creates the GitHub release.

Version control is [jj](https://jj-vcs.dev/), not raw git.

## Version scheme

- `vMAJOR.MINOR.PATCH` for stable releases.
- `vMAJOR.MINOR.PATCH-rcN` for release candidates.
- The binary version lives in `cmd/root.go` (`var version`).
- `CHANGELOG.md` uses the same version without the leading `v`.
- Tag the release commit itself, not a later empty working-copy commit.

## Pre-flight

1. Working copy is clean: `jj status`.
2. Tests pass: `CGO_ENABLED=0 go test ./...`.
3. Vet passes: `go vet ./...`.
4. Local build reports the expected version: `mise run build` then
   `./build/chirashi --version`.
5. `CHANGELOG.md` has an entry for the version.
6. New formats have a row in `docs/validation-status.md` with an honest
   evidence level.
7. Device limit changes are reflected in `docs/device-slice-limits.md` and
   `README.md`.

## Release candidate

Use an RC when a new format has only structural or round-trip coverage and has
not been imported on real hardware.

```bash
cd /home/g/Projects/chirashi

# Start a release commit on top of the feature commit.
jj new

# Bump the version and changelog heading.
#   cmd/root.go:      var version = "v1.9.0-rc1"
#   CHANGELOG.md:     ## [1.9.0-rc1] - YYYY-MM-DD

jj describe -m "chore: release v1.9.0-rc1"
jj bookmark move main --to @
jj tag set v1.9.0-rc1 -r @

jj git push --bookmark main
jj git push --tag v1.9.0-rc1
```

After a push, jj makes the released commit immutable and creates a new empty
working-copy commit on top. That is expected.

The release workflow currently creates a normal release even for `-rc` tags.
Until the workflow is fixed, mark it manually:

```bash
gh release edit v1.9.0-rc1 --prerelease
```

Watch CI:

```bash
gh run list --limit 5
gh run watch <run-id> --exit-status
gh release view v1.9.0-rc1 --json tagName,isPrerelease,assets
```

Do **not** download release binaries just to inspect checksums. Read the
release asset list with `gh release view ... --json assets`, or stream
`CHECKSUMS.txt` from the release.

## Final release after a passing RC

1. Change the changelog heading from `[x.y.z-rcN]` to `[x.y.z]`.
2. Bump `cmd/root.go` to `vX.Y.Z`.
3. Commit `chore: release vX.Y.Z`.
4. Move `main` to the release commit.
5. Push `main`.
6. Tag `vX.Y.Z` and push the tag.
7. Confirm CI and the GitHub release.
8. Record hardware validation results in `docs/validation-status.md`.

## Failed RC

- Fix on `main` as normal commits.
- Tag the next candidate: `vX.Y.Z-rc2`.
- Do not move an already pushed tag. Delete locally and remotely only if the
  tag is broken and no one could have consumed it, then re-tag.

## What CI produces

Per platform: Linux amd64/arm64, macOS amd64/arm64, Windows amd64.

- `chirashi-<version>-<os>-<arch>.tar.gz` (`.zip` on Windows)
- `CHECKSUMS.txt`

Binaries are static (`CGO_ENABLED=0`), no frameworks or DLLs.

## Prerelease automation

The release workflow should mark tags containing `-` as prereleases. Add this
to the `softprops/action-gh-release` step:

```yaml
with:
  files: dist/*
  fail_on_unmatched_files: false
  prerelease: ${{ contains(github.ref_name, '-') }}
```

## Post-release checklist

- [ ] GitHub release exists and has all five archives plus `CHECKSUMS.txt`.
- [ ] `gh release view <tag> --json isPrerelease` matches the intent.
- [ ] `./build/chirashi --version` (built from the tag) matches.
- [ ] pkg.go.dev shows the new tag on its next fetch.
- [ ] Homebrew tap and Scoop bucket point at the new version (see below).
- [ ] New format tested on hardware if available; update
      `docs/validation-status.md`.

## Package managers

Downstream packaging is manual and lives outside this repository:

- Homebrew tap: `g-lok/homebrew-tap`, `chirashi.rb`
- Scoop bucket: `g-lok/scoop-bucket`, `bucket/chirashi.json`

After the release is published, bump both to the new version and replace their
hashes with the values from `CHECKSUMS.txt`. Stream the checksums instead of
downloading archives:

```bash
gh release download vX.Y.Z -p CHECKSUMS.txt -O -
```

For the formula keep `version 'vX.Y.Z'` and update the four `sha256` lines.
For the bucket update `version`, the Windows `url`, `hash`, and `extract_dir`
(`chirashi-vX.Y.Z-windows-amd64`). Commit with the same style as previous
bumps: `chirashi X.Y.Z`.
