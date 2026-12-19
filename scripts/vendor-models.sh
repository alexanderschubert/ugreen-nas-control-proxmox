#!/bin/sh
# Refreshes internal/server/demomodels.json, the model catalogue of the demo mode, from a checkout of the Unraid plugin (MIT).
#   scripts/vendor-models.sh /path/to/ugreen-nas-control
# Needs bun. The result is committed; the Go build does not need bun.
set -eu
orig=${1:?usage: vendor-models.sh <path to the ugreen-nas-control checkout>}
here=$(cd "$(dirname "$0")/.." && pwd)
bun "$here/scripts/vendor/models.ts" "$orig" "$here/internal/server/demomodels.json"
echo "from $(git -C "$orig" rev-parse HEAD)"
