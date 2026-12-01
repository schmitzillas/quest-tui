#!/usr/bin/env bash
# Build release archives for all supported platforms into dist/.
# Usage: scripts/dist.sh v1.2.3
set -euo pipefail

version="${1:-dev}"
root="$(cd "$(dirname "$0")/.." && pwd)"
out="$root/dist"
rm -rf "$out"
mkdir -p "$out"

targets=(
  "windows amd64"
  "windows arm64"
  "darwin arm64"
  "darwin amd64"
  "linux amd64"
  "linux arm64"
)

for target in "${targets[@]}"; do
  read -r os arch <<<"$target"
  name="quest-${version}-${os}-${arch}"
  stage="$out/$name"
  mkdir -p "$stage"
  binary="quest"
  [[ $os == windows ]] && binary="quest.exe"
  # Pure-Go SQLite: no C toolchain needed for cross-compiling.
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -C "$root" -trimpath \
    -ldflags "-s -w -X main.version=$version" -o "$stage/$binary" ./cmd/quest
  cp "$root/README.md" "$stage/"
  if [[ $os == linux ]]; then
    cp "$root/assets/mission.svg" "$stage/"
  fi
  if [[ $os == windows ]]; then
    (cd "$out" && zip -qr "$name.zip" "$name")
  else
    tar -C "$out" -czf "$out/$name.tar.gz" "$name"
  fi
  rm -rf "$stage"
  echo "built $name"
done

(cd "$out" && sha256sum quest-* > SHA256SUMS)
echo "checksums: $out/SHA256SUMS"
