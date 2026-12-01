#!/usr/bin/env bash
# Regenerate platform icons from assets/mission.svg.
# Needs rsvg-convert and ImageMagick; writes assets/mission.ico and assets/mission.icns.
set -euo pipefail
cd "$(dirname "$0")/.."
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

for size in 16 24 32 48 64 128 256 512 1024; do
  rsvg-convert -w "$size" -h "$size" assets/mission.svg -o "$tmp/$size.png"
done

# Windows: one .ico with the sizes Explorer, the taskbar and shortcuts use.
magick "$tmp"/{16,24,32,48,64,128,256}.png assets/mission.ico

# macOS: .icns is a list of PNG chunks tagged by size.
python3 - "$tmp" assets/mission.icns <<'PY'
import struct, sys
src, out = sys.argv[1], sys.argv[2]
chunks = [("icp4", 16), ("icp5", 32), ("icp6", 64), ("ic07", 128), ("ic08", 256),
          ("ic09", 512), ("ic10", 1024), ("ic11", 32), ("ic12", 64), ("ic13", 256), ("ic14", 512)]
body = b""
for tag, size in chunks:
    data = open(f"{src}/{size}.png", "rb").read()
    body += tag.encode() + struct.pack(">I", len(data) + 8) + data
open(out, "wb").write(b"icns" + struct.pack(">I", len(body) + 8) + body)
PY
echo "wrote assets/mission.ico and assets/mission.icns"
