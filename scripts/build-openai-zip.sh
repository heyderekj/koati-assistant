#!/usr/bin/env bash
# Makes the ZIP for "Upload new version" on Koati's page at platform.openai.com/plugins.
#
#   bash scripts/build-openai-zip.sh [folder to put it in]
#
# Raise `version` in plugin.json first: OpenAI takes only one higher than the
# last. Never add sign-in details for a reviewer; those go in the dashboard.
#
# The ZIP is laid out like 1.0.1, the version OpenAI made from its old form:
# .codex-plugin/plugin.json, .mcp.json and the same sign-in. 1.2.0 used the
# newer root plugin.json and mcp.json. OpenAI approved it, then refused to
# publish it: "Invalid plugin bundle". The words come from plugin.json, and
# openai/ holds what only this ZIP needs.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
out="$(cd "${1:-$root}" && pwd)"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT

cd "$root"
mkdir "$stage/.codex-plugin"
cp -R skills assets "$stage/"
cp openai/mcp.json "$stage/.mcp.json"
version="$(python3 - "$stage/.codex-plugin/plugin.json" <<'PY'
import json, sys

listing = json.load(open("plugin.json"))
openai = listing["extensions"]["com.openai"]
openai["review"] = json.load(open("openai/review.json"))
made = {k: listing[k] for k in ("name", "version", "description", "author", "homepage", "keywords")}
made |= {
    "mcpServers": "./.mcp.json",
    "skills": "./skills/",
    "interface": openai.pop("interface"),
    "extensions": {"com.openai": openai},
}
json.dump(made, open(sys.argv[1], "w"), indent=2, ensure_ascii=False)
print(listing["version"])
PY
)"
file="$out/koati-openai-$version.zip"

rm -f "$file"
(cd "$stage" && zip -9qrXD "$file" .codex-plugin .mcp.json skills assets -x '*.DS_Store')
echo "$file"
