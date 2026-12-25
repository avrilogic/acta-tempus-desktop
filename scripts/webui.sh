#!/usr/bin/env bash
# Builds the web UI and puts it where Go embeds it (internal/webui/dist).
set -euo pipefail
cd "$(dirname "$0")/../webui"
[ -d node_modules ] || npm ci --no-audit --no-fund
npm run build
find ../internal/webui/dist -mindepth 1 ! -name .gitkeep -delete
cp -r build/. ../internal/webui/dist/
