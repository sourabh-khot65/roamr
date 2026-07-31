#!/bin/bash
# Build Roamr.app — the menu-bar companion to the roamr CLI.
# No Xcode needed: swiftc (from the Command Line Tools) compiles a single source,
# and the .app is just a folder we assemble by hand.
# Usage: bash macos/build.sh   (from anywhere)
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP="$HERE/Roamr.app"

command -v swiftc >/dev/null || { echo "error: swiftc not found — install the Command Line Tools (xcode-select --install)"; exit 1; }

rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS"
cp "$HERE/Info.plist" "$APP/Contents/Info.plist"
swiftc -O "$HERE/RoamrMenubar.swift" -o "$APP/Contents/MacOS/RoamrMenubar"

echo "Built $APP"
echo
echo "Next:"
echo "  Run it:  open '$APP'   (first time: right-click → Open to clear Gatekeeper)"
echo "  It needs the roamr CLI on PATH: brew install --cask sourabh-khot65/tap/roamr"
