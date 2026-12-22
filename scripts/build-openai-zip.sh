#!/usr/bin/env bash
# Makes the ZIP for "Upload new version" on Koati's page at platform.openai.com/plugins.
#
#   bash scripts/build-openai-zip.sh [folder to put it in]
#
# Raise `version` in plugin.json first: OpenAI takes only one higher than the
# last. Never add sign-in details for a reviewer; those go in the dashboard.
set -euo pipefail
cd "$(dirname "$0")/.."

out="$(cd "${1:-.}" && pwd)"
version="$(sed -n 's/^ *"version": "\([^"]*\)".*/\1/p' plugin.json | head -1)"
file="$out/koati-openai-$version.zip"

rm -f "$file"
zip -qrX "$file" plugin.json mcp.json skills assets -x '*.DS_Store'
echo "$file"
