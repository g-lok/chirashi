#!/usr/bin/env python3
"""Tests for the Homebrew/Scoop release manifest updater."""

from __future__ import annotations

import json
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import update_package_managers as updater
import verify_package_manifests as verifier

HASHES = {
    "darwin-amd64": "a" * 64,
    "darwin-arm64": "b" * 64,
    "linux-amd64": "c" * 64,
    "linux-arm64": "d" * 64,
    "windows-amd64": "e" * 64,
}

HOMEBREW = """\
class Chirashi < Formula
  desc 'Cross-format sliced instrument converter'
  homepage 'https://github.com/g-lok/chirashi'
  license 'MIT'

  version 'v1.9.0'

  on_macos do
    on_intel do
      url "https://example.test/chirashi-#{version}-darwin-amd64.tar.gz"
      sha256 '1111111111111111111111111111111111111111111111111111111111111111'
    end
    on_arm do
      url "https://example.test/chirashi-#{version}-darwin-arm64.tar.gz"
      sha256 '2222222222222222222222222222222222222222222222222222222222222222'
    end
  end

  on_linux do
    on_intel do
      url "https://example.test/chirashi-#{version}-linux-amd64.tar.gz"
      sha256 '3333333333333333333333333333333333333333333333333333333333333333'
    end
    on_arm do
      url "https://example.test/chirashi-#{version}-linux-arm64.tar.gz"
      sha256 '4444444444444444444444444444444444444444444444444444444444444444'
    end
  end
end
"""

SCOOP = {
    "version": "1.9.0",
    "description": "Cross-format sliced instrument converter",
    "homepage": "https://github.com/g-lok/chirashi",
    "license": "MIT",
    "architecture": {
        "64bit": {
            "url": "https://example.test/chirashi-v1.9.0-windows-amd64.zip",
            "hash": "5" * 64,
            "extract_dir": "chirashi-v1.9.0-windows-amd64",
        }
    },
    "bin": "chirashi.exe",
    "autoupdate": {
        "architecture": {
            "64bit": {
                "url": "https://example.test/chirashi-v$version-windows-amd64.zip",
                "extract_dir": "chirashi-v$version-windows-amd64",
            }
        }
    },
}

TAG = "v1.10.0"


def write_checksums(path: Path) -> None:
    lines = [
        f"{HASHES[platform]}  chirashi-{TAG}-{platform}.{suffix}"
        for platform, suffix in (
            ("darwin-amd64", "tar.gz"),
            ("darwin-arm64", "tar.gz"),
            ("linux-amd64", "tar.gz"),
            ("linux-arm64", "tar.gz"),
            ("windows-amd64", "zip"),
        )
    ]
    path.write_text("\n".join(lines) + "\n", encoding="utf-8")


def asset_sums() -> dict[str, str]:
    return {
        f"chirashi-{TAG}-{platform}.tar.gz": HASHES[platform]
        for platform in ("darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64")
    } | {f"chirashi-{TAG}-windows-amd64.zip": HASHES["windows-amd64"]}


class UpdateHomebrewTest(unittest.TestCase):
    def test_rewrites_version_and_all_hashes(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            formula = Path(tmp, "chirashi.rb")
            formula.write_text(HOMEBREW, encoding="utf-8")

            updater.update_homebrew(formula, TAG, asset_sums())

            text = formula.read_text(encoding="utf-8")
            self.assertIn(f"version '{TAG}'", text)
            self.assertNotIn("version 'v1.9.0'", text)
            for platform in ("darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64"):
                self.assertIn(HASHES[platform], text)
                self.assertIn(f"chirashi-#{{version}}-{platform}.tar.gz", text)

    def test_missing_asset_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            formula = Path(tmp, "chirashi.rb")
            formula.write_text(HOMEBREW, encoding="utf-8")
            sums = asset_sums()
            del sums[f"chirashi-{TAG}-linux-arm64.tar.gz"]

            with self.assertRaises(SystemExit):
                updater.update_homebrew(formula, TAG, sums)


class UpdateScoopTest(unittest.TestCase):
    def test_rewrites_version_url_hash_and_extract_dir(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            manifest = Path(tmp, "chirashi.json")
            manifest.write_text(json.dumps(SCOOP), encoding="utf-8")

            updater.update_scoop(manifest, TAG, asset_sums())

            data = json.loads(manifest.read_text(encoding="utf-8"))
            self.assertEqual(data["version"], "1.10.0")
            arch = data["architecture"]["64bit"]
            self.assertEqual(
                arch["url"],
                "https://example.test/chirashi-v1.10.0-windows-amd64.zip",
            )
            self.assertEqual(arch["extract_dir"], "chirashi-v1.10.0-windows-amd64")
            self.assertEqual(arch["hash"], HASHES["windows-amd64"])
            self.assertEqual(
                data["autoupdate"]["architecture"]["64bit"]["url"],
                "https://example.test/chirashi-v$version-windows-amd64.zip",
            )

    def test_preserves_v_prefixed_version_style(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            manifest = Path(tmp, "chirashi.json")
            data = json.loads(json.dumps(SCOOP))
            data["version"] = "v1.9.0"
            manifest.write_text(json.dumps(data), encoding="utf-8")

            updater.update_scoop(manifest, TAG, asset_sums())

            data = json.loads(manifest.read_text(encoding="utf-8"))
            self.assertEqual(data["version"], TAG)
            self.assertEqual(
                data["architecture"]["64bit"]["extract_dir"],
                f"chirashi-{TAG}-windows-amd64",
            )

    def test_missing_asset_fails(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            manifest = Path(tmp, "chirashi.json")
            manifest.write_text(json.dumps(SCOOP), encoding="utf-8")
            sums = asset_sums()
            del sums[f"chirashi-{TAG}-windows-amd64.zip"]

            with self.assertRaises(SystemExit):
                updater.update_scoop(manifest, TAG, sums)


class VerifyManifestsTest(unittest.TestCase):
    def test_updated_manifests_verify(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            formula = Path(tmp, "chirashi.rb")
            formula.write_text(HOMEBREW, encoding="utf-8")
            manifest = Path(tmp, "chirashi.json")
            manifest.write_text(json.dumps(SCOOP), encoding="utf-8")
            checksums = Path(tmp, "CHECKSUMS.txt")
            write_checksums(checksums)
            sums = asset_sums()

            updater.update_homebrew(formula, TAG, sums)
            updater.update_scoop(manifest, TAG, sums)
            verifier.verify(TAG, sums, formula, manifest)

    def test_verifier_rejects_stale_manifest(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            formula = Path(tmp, "chirashi.rb")
            formula.write_text(HOMEBREW, encoding="utf-8")
            manifest = Path(tmp, "chirashi.json")
            manifest.write_text(json.dumps(SCOOP), encoding="utf-8")

            with self.assertRaises(SystemExit):
                verifier.verify(TAG, asset_sums(), formula, manifest)


class MainTest(unittest.TestCase):
    def test_refuses_prerelease_tags(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            checksums = Path(tmp, "CHECKSUMS.txt")
            write_checksums(checksums)
            argv = [
                "update_package_managers.py",
                "--version",
                "v1.10.0-rc1",
                "--checksums",
                str(checksums),
                "--homebrew",
                str(Path(tmp, "chirashi.rb")),
                "--scoop",
                str(Path(tmp, "chirashi.json")),
            ]

            with mock.patch.object(sys, "argv", argv):
                with self.assertRaises(SystemExit):
                    updater.main()


if __name__ == "__main__":
    unittest.main()
