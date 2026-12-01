#!/usr/bin/env bash
# Start the local MQTT broker and run the backend in the foreground.
set -euo pipefail

PROJECT_ROOT=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)

for dependency in docker go; do
  if ! command -v "$dependency" >/dev/null 2>&1; then
    echo "Missing dependency: $dependency. Install Go 1.26 and Docker with Docker Compose." >&2
    exit 1
  fi
done
docker compose version >/dev/null

cd "$PROJECT_ROOT"
docker compose up -d mosquitto

cd services/backend
mkdir -p bin
go build -o bin/server ./cmd/server
# Running the binary directly delivers Ctrl+C/SIGTERM to the server so it can
# drain MQTT writes and close SQLite cleanly. The broker stays available.
exec ./bin/server
