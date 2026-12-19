#!/usr/bin/env bash
# Build the single-layer ARM64 archive for RouterOS. No Docker daemon required.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
out=${DIST_DIR:-"$root/dist"}
version=2.3.0-ru4
archive=tg-ru4-ros.tar
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

# Keep local workspace overrides and integration endpoints out of this build.
export GOTOOLCHAIN=local GOWORK=off GOENV=off
unset TT_TEST_TRANSMISSION_URL TT_TEST_TRANSMISSION_AUTH TT_DEMO_FILE GOFLAGS GOEXPERIMENT
(
    cd "$root/src"
    go version
    go mod download
    go mod verify
    go test -mod=readonly -count=1 ./...
    go vet -mod=readonly ./...
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build \
        -buildvcs=false -mod=readonly -trimpath -tags timetzdata \
        -ldflags="-s -w -X github.com/pyed/transmission-telegram/v2/internal/config.Version=$version" \
        -o "$work/transmission-telegram" .
)
python3 -I "$root/pack/build_image.py" "$work/transmission-telegram" "$work/$archive" --version "$version"
mkdir -p "$out"
mv -f "$work/$archive" "$out/$archive"
mv -f "$work/SHA256SUMS" "$out/SHA256SUMS"
printf 'Output: %s\n' "$out"
