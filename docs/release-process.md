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

The release workflow marks any tag containing `-` as a prerelease and skips
the package-manager update job, so an RC never replaces a stable Homebrew or
Scoop version. Confirm the prerelease flag after the run:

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

The release workflow marks tags containing `-` as prereleases and skips the
package-manager job for them:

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
- [ ] Homebrew tap and Scoop bucket point at the new version (automatic for
      stable tags; check the `package-managers` job).
- [ ] New format tested on hardware if available; update
      `docs/validation-status.md`.

## Package managers

Downstream manifests live outside this repository:

- Homebrew tap: `g-lok/homebrew-tap`, `chirashi.rb`
- Scoop bucket: `g-lok/scoop-bucket`, `bucket/chirashi.json`

Stable releases (tags without `-`) update both manifests automatically. The
`package-managers` job in `.github/workflows/release.yml` runs after the GitHub
release is published:

1. downloads `CHECKSUMS.txt` from the new release (no archive download);
2. checks out both packaging repositories;
3. runs `.github/scripts/update_package_managers.py` to rewrite the version and
   hashes;
4. commits `chirashi X.Y.Z` and pushes to `main` in each repository.

Tags containing `-` (release candidates) skip the job, so a prerelease never
replaces a stable package-manager version.

### Required secret: `PACKAGING_TOKEN`

The release job needs a token that can write to the two packaging repos. The
default `GITHUB_TOKEN` is scoped to this repository only, so it cannot push
there.

Create a fine-grained personal access token:

1. GitHub → Settings → Developer settings → Personal access tokens →
   Fine-grained tokens → **Generate new token**.
2. Resource owner: `g-lok`.
3. Repository access: **Only select repositories** →
   `g-lok/homebrew-tap` and `g-lok/scoop-bucket`.
4. Permissions → Repository permissions → **Contents: Read and write**.
   Nothing else is needed.
5. Set a short expiry and note the renewal date; the release job fails with a
   clear error once the token expires.

Store it on this repository:

```bash
gh secret set PACKAGING_TOKEN --repo g-lok/chirashi
```

Paste the token when prompted. The value is masked in logs and is only passed
to the checkout steps that clone the packaging repositories. Never echo it,
never commit it, and never make the `package-managers` job run on
`pull_request` or `pull_request_target` events:

- the workflow only runs on `v*` tag pushes;
- the job has `permissions: contents: read`, so `GITHUB_TOKEN` cannot write to
  this repository;
- no step prints `PACKAGING_TOKEN`.

### Manual fallback

If the token is missing or expired, the release itself still succeeds and only
the `package-managers` job fails. Bump the manifests by hand:

```bash
gh release download vX.Y.Z -p CHECKSUMS.txt -O -
```

For the formula keep `version 'vX.Y.Z'` and update the four `sha256` lines.
For the bucket update `version`, the Windows `url`, `hash`, and `extract_dir`
(`chirashi-vX.Y.Z-windows-amd64`). Commit with the same style as previous
bumps: `chirashi X.Y.Z`.

### Testing the updater locally

The script is idempotent and only needs public metadata:

```bash
gh release download vX.Y.Z -p CHECKSUMS.txt -O ~/tmp/CHECKSUMS.txt
python3 .github/scripts/update_package_managers.py \
  --version vX.Y.Z \
  --checksums ~/tmp/CHECKSUMS.txt \
  --homebrew /path/to/homebrew-tap/chirashi.rb \
  --scoop /path/to/scoop-bucket/bucket/chirashi.json
```

It refuses prerelease tags and fails when an expected archive hash is missing
from `CHECKSUMS.txt`. The same checks run in CI:

```bash
cd .github/scripts
python3 -m unittest discover -s . -p 'test_*.py' -v
```

After the update, the release workflow also runs
`verify_package_manifests.py`, which re-reads both manifests and checks the
version plus every archive hash before pushing. A manifest that does not point
at the tag, or that keeps a stale hash, fails the job instead of being
published.
