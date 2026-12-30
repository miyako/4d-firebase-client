#!/usr/bin/env python3
"""Validate that the feature contract JSON matches the Go catalog and release matrix."""
import argparse
import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[1]
PHASE = {"0.1.0": 0, "0.2.0": 2, "0.3.0": 3}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=ROOT)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    root = args.root
    catalog = json.loads((root / "contracts/command-catalog.json").read_text())
    release = json.loads((root / "contracts/release-catalog.json").read_text())
    source = (root / "cli/catalog.go").read_text()
    implemented = set(re.findall(r'"([a-z]+\.[a-z.]+)":\s*\{ID:', source))
    contract = {entry["command"] for entry in catalog["commands"]}
    if implemented != contract:
        raise SystemExit("contract drift: Go commands " + str(sorted(implemented ^ contract)))
    listed = []
    for version in release["releases"]:
        for command in version["commands"]:
            if command not in contract:
                raise SystemExit("release catalog references unknown command " + command)
            listed.append(command)
    if len(listed) != len(set(listed)):
        raise SystemExit("release catalog repeats a command")
    if set(listed) != contract:
        raise SystemExit("release catalog does not cover the complete closed catalog")
    errors = json.loads((root / "contracts/error-codes.json").read_text())
    codes = {entry["code"] for entry in errors["codes"]}
    expected = {"invalid_arguments", "unsupported_target", "missing_executable", "asset_mismatch", "launch_failed", "agent_failed", "timeout", "nonzero_exit", "malformed_protocol", "firebase_error", "auth_failed", "permission_denied", "network_error", "queue_overflow", "frame_too_large", "cancelled"}
    if not expected <= codes:
        raise SystemExit("error contract is missing " + str(sorted(expected - codes)))
    if args.check:
        print("feature contracts are consistent")
    else:
        print("feature contracts are consistent")


if __name__ == "__main__":
    main()
