#!/bin/sh
# Builds Koati.app's program for both kinds of Mac, for the Go helper to embed.
set -e
cd "$(dirname "$0")"
swiftc -O -target arm64-apple-macos13 main.swift -o /tmp/Koati-arm64
swiftc -O -target x86_64-apple-macos13 main.swift -o /tmp/Koati-x86_64
lipo -create /tmp/Koati-arm64 /tmp/Koati-x86_64 -output Koati
rm /tmp/Koati-arm64 /tmp/Koati-x86_64
