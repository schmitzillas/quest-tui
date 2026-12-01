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
  case $os in
    linux)
      cp "$root/assets/mission.svg" "$stage/"
      ;;
    windows)
      # Installer adds a Start menu entry and a Windows Terminal profile with the icon.
      cp "$root/assets/mission.ico" "$stage/"
      for script in install.ps1 install.cmd; do
        sed 's/\r*$/\r/' "$root/packaging/windows/$script" >"$stage/$script" # CRLF for Windows
      done
      ;;
    darwin)
      # Mission.app: a launcher with the icon that opens quest in a terminal window.
      app="$stage/Mission.app/Contents"
      mkdir -p "$app/MacOS" "$app/Resources"
      sed "s/@VERSION@/${version#v}/g" "$root/packaging/macos/Info.plist" >"$app/Info.plist"
      cp "$root/packaging/macos/Mission" "$app/MacOS/Mission"
      cp "$stage/quest" "$app/MacOS/quest"
      chmod 755 "$app/MacOS/Mission" "$app/MacOS/quest"
      cp "$root/assets/mission.icns" "$app/Resources/mission.icns"
      ;;
  esac
  if [[ $os == windows ]]; then
    (cd "$out" && zip -qr "$name.zip" "$name")
  else
    tar -C "$out" -czf "$out/$name.tar.gz" "$name"
  fi
  rm -rf "$stage"
  echo "built $name"
done

if command -v sha256sum >/dev/null; then
  (cd "$out" && sha256sum quest-* >SHA256SUMS)
else
  (cd "$out" && shasum -a 256 quest-* >SHA256SUMS) # macOS
fi
echo "checksums: $out/SHA256SUMS"
