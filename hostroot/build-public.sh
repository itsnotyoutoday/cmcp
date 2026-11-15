#!/bin/sh
# Build the public static bundle for Cloudflare Pages (project "cmcp-packs") into dist/public. Local only:
# nothing is uploaded and no credentials are read. The signing key lives outside the repository.
#   sh hostroot/build-public.sh                      # signed if the default key exists, else unsigned (with a warning)
#   ORIGIN=https://packs.example.org sh hostroot/build-public.sh
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
cd "$here/go"
go build -o "$here/dist/cmcp-host" ./cmd/cmcp-host
case "$(uname)" in Darwin) def="$HOME/Library/Application Support/cmcp-host/signing.key";; *) def="${XDG_CONFIG_HOME:-$HOME/.config}/cmcp-host/signing.key";; esac
key=${KEY:-$def}
if [ ! -f "$key" ]; then echo "no signing key at $key: run  $here/dist/cmcp-host keygen  first (building UNSIGNED)"; key=""; fi
"$here/dist/cmcp-host" publish-bundle --force --origin "${ORIGIN:-https://cmcp-packs.pages.dev}" ${key:+--key "$key"}
