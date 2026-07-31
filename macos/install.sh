#!/bin/bash
# Build Roamr.app and move it into /Applications, then open it.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
bash "$HERE/build.sh"

rm -rf "/Applications/Roamr.app"
cp -R "$HERE/Roamr.app" "/Applications/Roamr.app"
echo "Installed to /Applications/Roamr.app"
open "/Applications/Roamr.app"
