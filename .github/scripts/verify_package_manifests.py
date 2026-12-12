#!/usr/bin/env python3
"""Verify release manifests point at the new tag and use its checksums."""

from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

from update_package_managers import HOMEBREW_PLATFORMS, parse_checksums, require_asset


def verify(tag: str, sums: dict[str, str], homebrew: Path, scoop: Path) -> None:
    formula = homebrew.read_text(encoding="utf-8")
    if not re.search(r"version\s+['\"]" + re.escape(tag) + r"['\"]", formula):
        raise SystemExit(f"{homebrew} is not at {tag}")
    for platform in HOMEBREW_PLATFORMS:
        digest = require_asset(sums, f"chirashi-{tag}-{platform}.tar.gz")
        if digest not in formula:
            raise SystemExit(f"{homebrew} is missing the {platform} hash")

    data = json.loads(scoop.read_text(encoding="utf-8"))
    version = str(data.get("version", ""))
    if version not in (tag, tag[1:]):
        raise SystemExit(f"{scoop} is at {version}, expected {tag}")
    blob = json.dumps(data)
    if tag not in blob:
        raise SystemExit(f"{scoop} does not reference {tag}")
    digest = require_asset(sums, f"chirashi-{tag}-windows-amd64.zip")
    if data.get("architecture", {}).get("64bit", {}).get("hash") != digest:
        raise SystemExit(f"{scoop} has the wrong Windows hash")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True, help="release tag, e.g. v1.10.0")
    parser.add_argument("--checksums", required=True, type=Path)
    parser.add_argument("--homebrew", required=True, type=Path)
    parser.add_argument("--scoop", required=True, type=Path)
    args = parser.parse_args()

    tag = args.version.strip()
    if not tag.startswith("v"):
        tag = f"v{tag}"
    verify(tag, parse_checksums(args.checksums), args.homebrew, args.scoop)
    return 0


if __name__ == "__main__":
    sys.exit(main())
