#!/usr/bin/env bash
# Builds the binaries of a release for all platforms, with their checksums, into dist/.
#
# Usage: scripts/build-binaries.sh VERSION, such as v1.2.3
#
# Build the dashboard first, with "bun run build" in the dashboard's folder.
set -euo pipefail

cd "$(dirname "$0")/.."

version=${1:?"usage: scripts/build-binaries.sh VERSION"}

if [ ! -f internal/dashboard/dist/200.html ]; then
  echo "The dashboard isn't built, so the binaries would serve a placeholder." >&2
  exit 1
fi

rm -rf dist
mkdir dist
for platform in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os=${platform%/*}
  arch=${platform#*/}
  folder="mail-poller_${version}_${os}_${arch}"
  mkdir "dist/$folder"
  # With a folder as its output, "go build" adds the ".exe" for Windows itself.
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "dist/$folder/" .
  cp LICENSE "dist/$folder/"
  if [ "$os" = windows ]; then
    (cd dist && zip --quiet --recurse-paths "$folder.zip" "$folder")
  else
    tar -C dist -czf "dist/$folder.tar.gz" "$folder"
  fi
  rm -r "dist/${folder:?}"
done

cd dist
shasum --algorithm 256 mail-poller_* | tee checksums.txt
