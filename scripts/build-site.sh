#!/bin/sh
# Builds the site for a static host: the start page of site/ and, in demo/, the page of web/ plus the answers of the service in demo mode
# as files and site/demo-shim.js, which serves them. Output: build/site (open it over http, for example `python3 -m http.server -d build/site`).
set -eu
cd "$(dirname "$0")/.."

site=build/site
out=$site/demo
tmp=$(mktemp -d)
pid=
trap '[ -n "$pid" ] && kill "$pid" 2>/dev/null; rm -rf "$tmp"' EXIT

go build -o "$tmp/service" ./cmd/ugreen-nas-proxmox
port=${PORT:-18444}
"$tmp/service" -demo -listen "127.0.0.1:$port" -config "$tmp/config.json" >"$tmp/log" 2>&1 &
pid=$!
for i in $(seq 1 50); do
	curl -fs "http://127.0.0.1:$port/api/status" >/dev/null 2>&1 && break
	[ "$i" = 50 ] && { echo "the service did not start:"; cat "$tmp/log"; exit 1; }
	sleep 0.2
done

rm -rf "$site"
mkdir -p "$out/api"
cp -r web/. "$out/"
rm -f "$out/embed.go" "$out/web_test.go"
for f in status config update history; do
	curl -fs "http://127.0.0.1:$port/api/$f" >"$out/api/$f.json"
done
curl -fs "http://127.0.0.1:$port/api/history?range=24h" >"$out/api/history-24h.json"
cp internal/server/demomodels.json "$out/api/demo-models.json"

cp site/demo-shim.js "$out/demo-shim.js"
sed -i 's#<script src="app.js"></script>#<script src="demo-shim.js"></script>\n<script src="app.js"></script>#' "$out/index.html"
grep -q demo-shim.js "$out/index.html" || { echo "index.html has no app.js tag to put the shim before"; exit 1; }
cp site/index.html site/models.json web/logo.svg "$site/"
echo "built $site"
