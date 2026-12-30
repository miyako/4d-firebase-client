#!/usr/bin/env python3
"""Download and verify the pinned official Firebase CLI assets into component Resources."""
import argparse
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import tempfile
import urllib.request


def digest(path):
    value = hashlib.sha256()
    with path.open("rb") as handle:
        for block in iter(lambda: handle.read(1024 * 1024), b""):
            value.update(block)
    return value.hexdigest()


def download(url, destination, expected, size):
    if destination.exists() and destination.stat().st_size == size and digest(destination) == expected:
        return
    with urllib.request.urlopen(url, timeout=120) as response, destination.open("wb") as output:
        shutil.copyfileobj(response, output)
    if destination.stat().st_size != size or digest(destination) != expected:
        destination.unlink()
        raise ValueError("upstream asset does not match the pinned size/SHA256")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[1])
    args = parser.parse_args()
    root = args.root.resolve()
    lock = json.loads((root / "cli/asset-lock.json").read_text(encoding="utf-8"))
    component = root / "component" / json.loads((root / "template.json").read_text())["repository"]
    mac_dir = component / "Resources/bin/macOS"
    win_dir = component / "Resources/bin/Windows"
    mac_dir.mkdir(parents=True, exist_ok=True)
    win_dir.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as scratch:
        scratch = Path(scratch)
        mac = scratch / lock["assets"]["macos"]["name"]
        win = scratch / lock["assets"]["windows"]["name"]
        download(lock["assets"]["macos"]["url"], mac, lock["assets"]["macos"]["sha256"], lock["assets"]["macos"]["bytes"])
        download(lock["assets"]["windows"]["url"], win, lock["assets"]["windows"]["sha256"], lock["assets"]["windows"]["bytes"])
        mac_target = mac_dir / "firebase"
        win_target = win_dir / "firebase.exe"
        shutil.copy2(mac, mac_target)
        shutil.copy2(win, win_target)
        mac_target.chmod(0o755)
        fallback = win_target.read_bytes()[:2]
        if fallback != b"MZ":
            raise ValueError("Windows upstream asset is not a PE executable")
        if subprocess.run(["uname", "-s"], capture_output=True, text=True).stdout.strip() == "Darwin":
            result = subprocess.run(["lipo", str(mac_target), "-verify_arch", "x86_64"], capture_output=True)
            if result.returncode:
                raise ValueError("macOS upstream asset is missing architecture x86_64")
        license_path = component / "Resources/licenses/firebase-tools/LICENSE"
        license_path.parent.mkdir(parents=True, exist_ok=True)
        url = "https://raw.githubusercontent.com/firebase/firebase-tools/" + lock["commit"] + "/LICENSE"
        try:
            with urllib.request.urlopen(url, timeout=30) as response:
                license_path.write_bytes(response.read())
        except Exception:
            if not license_path.exists():
                license_path.write_text("Firebase CLI is distributed by Google under the MIT license; see https://github.com/firebase/firebase-tools/blob/master/LICENSE\n", encoding="utf-8")
    print("upstream assets imported and hash-verified")


if __name__ == "__main__":
    main()
