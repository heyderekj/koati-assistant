#!/usr/bin/env bash
# Lists Koati in the official MCP Registry from server.json, as app.koati/koati.
#
#   bash scripts/publish-registry.sh
#
# Run it on your own computer. The first run makes a key, saves it in
# ~/.koati/mcp-registry.pem and prints a DNS record that proves koati.app is
# yours. Add the record, then run it again to publish. The key never goes in
# this repository.
#
# To change the listing later: edit server.json, raise its version, run this.
set -euo pipefail
cd "$(dirname "$0")/.."

domain=koati.app
key="${KOATI_REGISTRY_KEY:-$HOME/.koati/mcp-registry.pem}"

if ! command -v mcp-publisher >/dev/null; then
    echo "Install the registry's own tool first: brew install mcp-publisher" >&2
    exit 1
fi

if [ ! -f "$key" ]; then
    mkdir -p "$(dirname "$key")"
    # P-384, because the openssl that comes with macOS can't make Ed25519 keys.
    (umask 077 && openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:secp384r1 -out "$key.new")
    mv "$key.new" "$key"
fi

# The lines openssl prints under a heading, as one hex string.
hex() { grep -A4 "$1:" | tail -n +2 | grep -E '^ ' | tr -d ' :\n'; }

public="$(openssl ec -in "$key" -text -noout -conv_form compressed 2>/dev/null | hex pub | perl -ne 'print pack "H*", $_' | base64)" || true
if [ -z "$public" ]; then
    echo "Couldn't read the key at $key." >&2
    exit 1
fi
record="v=MCPv1; k=ecdsap384; p=$public"

if ! found="$(dig +short TXT "$domain")"; then
    echo "Couldn't look up $domain's DNS records. Check the connection and run this again." >&2
    exit 1
fi

if ! tr -d '"' <<<"$found" | grep -qF "$record"; then
    echo "Add this TXT record to $domain itself (name: @), wait a few minutes, then run this again:"
    echo
    echo "  $record"
    exit 0
fi

# The registry wants exactly 48 bytes. Some openssl versions add a leading 00, and
# the Mac's own drops leading zeros. The tool's released versions take the key only
# as a flag.
private="$(openssl ec -in "$key" -text -noout 2>/dev/null | hex priv | tail -c 96)"
private="$(printf '%96s' "$private" | tr ' ' 0)"

mcp-publisher login dns --algorithm ecdsap384 --domain "$domain" --private-key "$private"
mcp-publisher publish
