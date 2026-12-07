#!/bin/sh
# Build the universal executable the Go helper embeds.
set -eu
cd "$(dirname "$0")"
build_dir=$(mktemp -d)
trap 'rm -rf "$build_dir"' EXIT
swiftc -O -module-cache-path "$build_dir/cache" -target arm64-apple-macos13 main.swift TimerPanel.swift TimerAppearance.swift -o "$build_dir/arm64"
swiftc -O -module-cache-path "$build_dir/cache" -target x86_64-apple-macos13 main.swift TimerPanel.swift TimerAppearance.swift -o "$build_dir/x86_64"
lipo -create "$build_dir/arm64" "$build_dir/x86_64" -output Koati
