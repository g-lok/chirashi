#!/usr/bin/env python3
"""Update Homebrew and Scoop manifests for a chirashi release.

Only public release metadata (CHECKSUMS.txt) is read; no release archive is
downloaded. The script rewrites the version and hashes in:

  * <homebrew>/chirashi.rb
  * <scoop>/bucket/chirashi.json

It fails when an expected archive is missing from CHECKSUMS.txt, so a broken
release cannot silently publish a package-manager bump with stale hashes.
"""

from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

HEX64 = re.compile(r"^[0-9a-f]{64}$")
HOMEBREW_PLATFORMS = (
    "darwin-amd64",
    "darwin-arm64",
    "linux-amd64",
    "linux-arm64",
)


def parse_checksums(path: Path) -> dict[str, str]:
    sums: dict[str, str] = {}
    for line in path.read_text(encoding="utf-8").splitlines():
        parts = line.split()
        if len(parts) < 2:
            continue
        digest = parts[0].lower()
        name = parts[-1].lstrip("*")
        if HEX64.fullmatch(digest):
            sums[name] = digest
    if not sums:
        raise SystemExit(f"no SHA-256 entries found in {path}")
    return sums


def require_asset(sums: dict[str, str], asset: str) -> str:
    try:
        return sums[asset]
    except KeyError:
        raise SystemExit(f"missing {asset} in CHECKSUMS.txt") from None


def update_homebrew(path: Path, tag: str, sums: dict[str, str]) -> None:
    text = path.read_text(encoding="utf-8")
    version_line = re.compile(r"(?m)^(\s*version\s+)(['\"])[^'\"]*\2")
    match = version_line.search(text)
    if not match:
        raise SystemExit(f"could not find a version line in {path}")
    text = version_line.sub(
        lambda m: f"{m.group(1)}{m.group(2)}{tag}{m.group(2)}",
        text,
        count=1,
    )

    lines = text.splitlines(keepends=True)
    for platform in HOMEBREW_PLATFORMS:
        asset = f"chirashi-{tag}-{platform}.tar.gz"
        digest = require_asset(sums, asset)

        found = False
        needle = f"-{platform}.tar.gz"
        for i, line in enumerate(lines):
            if needle not in line or "url" not in line:
                continue
            for j in range(i + 1, len(lines)):
                if "sha256" not in lines[j]:
                    continue
                lines[j] = re.sub(
                    r"sha256\s+'[0-9a-f]{64}'",
                    f"sha256 '{digest}'",
                    lines[j],
                    count=1,
                )
                found = True
                break
            break
        if not found:
            raise SystemExit(f"could not find the sha256 block for {asset}")

    path.write_text("".join(lines), encoding="utf-8")
    print(f"homebrew: {path} -> {tag}")


def update_scoop(path: Path, tag: str, sums: dict[str, str]) -> None:
    text = path.read_text(encoding="utf-8")
    data = json.loads(text)
    old_version = str(data.get("version", ""))
    if not old_version:
        raise SystemExit(f"could not find a version field in {path}")
    old_tag = old_version if old_version.startswith("v") else f"v{old_version}"

    asset = f"chirashi-{tag}-windows-amd64.zip"
    digest = require_asset(sums, asset)

    # Preserve the manifest's existing version style: some buckets store
    # "1.2.3" while others store "v1.2.3".
    new_version = tag if old_version.startswith("v") else tag[1:]
    text = re.sub(
        r'("version"\s*:\s*")[^"]*(")',
        lambda m: f"{m.group(1)}{new_version}{m.group(2)}",
        text,
        count=1,
    )
    text = text.replace(old_tag, tag)
    text = re.sub(
        r'("hash"\s*:\s*")[0-9a-f]{64}(")',
        lambda m: f"{m.group(1)}{digest}{m.group(2)}",
        text,
        count=1,
    )

    data = json.loads(text)  # fail before writing if the rewrite broke the manifest
    blob = json.dumps(data)
    if tag not in blob:
        raise SystemExit(f"{path} does not reference {tag} after rewrite")
    if digest not in blob:
        raise SystemExit(f"{path} does not contain the {asset} digest after rewrite")
    path.write_text(text, encoding="utf-8")
    print(f"scoop: {path} -> {new_version}")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True, help="release tag, e.g. v1.9.1")
    parser.add_argument("--checksums", required=True, type=Path)
    parser.add_argument("--homebrew", required=True, type=Path)
    parser.add_argument("--scoop", required=True, type=Path)
    args = parser.parse_args()

    tag = args.version.strip()
    if not tag.startswith("v"):
        tag = f"v{tag}"
    if "-" in tag:
        raise SystemExit("refusing to update package managers for a prerelease tag")

    sums = parse_checksums(args.checksums)
    update_homebrew(args.homebrew, tag, sums)
    update_scoop(args.scoop, tag, sums)
    return 0


if __name__ == "__main__":
    sys.exit(main())
