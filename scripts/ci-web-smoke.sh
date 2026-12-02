#!/usr/bin/env bash
# Requires Docker, Go, pnpm, a web build, and Playwright with Chromium installed.
set -euo pipefail
cd "$(dirname "$0")/.."
SMOKE_DIR=$(mktemp -d)
BROKER_NAME="medical-smoke-${RANDOM}-$$"
SERVER_PID=
WEB_PID=
REPLAY_PIDS=()
cleanup() {
  local result=$?
  if (( result != 0 )); then
    cat "$SMOKE_DIR"/*.log 2>/dev/null || true
  fi
  for pid in "${REPLAY_PIDS[@]}"; do kill "$pid" 2>/dev/null || true; done
  for pid in "$SERVER_PID" "$WEB_PID"; do
    if [[ -n "$pid" ]]; then kill -- "-$pid" 2>/dev/null || true; fi
  done
  docker rm -f "$BROKER_NAME" >/dev/null 2>&1 || true
  rm -rf "$SMOKE_DIR"
}
trap cleanup EXIT

docker run -d --name "$BROKER_NAME" -p 127.0.0.1::1883 \
  -v "$PWD/infra/mosquitto/mosquitto.conf:/mosquitto/config/mosquitto.conf:ro" \
  eclipse-mosquitto:2 >/dev/null
BROKER="tcp://$(docker port "$BROKER_NAME" 1883/tcp)"
(cd services/backend && go build -o "$SMOKE_DIR/server" ./cmd/server && go build -o "$SMOKE_DIR/replay" ./cmd/replay)
DB_PATH="$SMOKE_DIR/smoke.db" HTTP_ADDR=127.0.0.1:8080 MQTT_ENABLED=true \
  MQTT_BROKER="$BROKER" PROCESSING_ENABLED=true \
  setsid "$SMOKE_DIR/server" >"$SMOKE_DIR/backend.log" 2>&1 &
SERVER_PID=$!
setsid pnpm --filter @medical/web exec vite preview --host 127.0.0.1 --port 5173 --strictPort >"$SMOKE_DIR/web.log" 2>&1 &
WEB_PID=$!

# Wait for subscription acknowledgement before publishing QoS 0 captures.
node <<'JS'
(async()=>{
 for(let i=0;i<120;i++){
  try{
   const health=await (await fetch('http://127.0.0.1:8080/api/v1/health')).json();
   const web=await fetch('http://127.0.0.1:5173');
   if(health.raw.ready && web.ok)return;
  }catch{}
  await new Promise(r=>setTimeout(r,500));
 }
 throw new Error('Backend subscription or web preview did not become ready');
})().catch(e=>{console.error(e);process.exitCode=1;});
JS
for capture in nominal faults; do
  "$SMOKE_DIR/replay" --broker "$BROKER" --device-id "smoke-$capture" \
    --capture "firmware/native/validation/$capture.jsonl.gz" >"$SMOKE_DIR/$capture.log" 2>&1 &
  REPLAY_PIDS+=("$!")
done
for pid in "${REPLAY_PIDS[@]}"; do wait "$pid"; done
REPLAY_PIDS=()
node <<'JS'
(async()=>{
 for(let i=0;i<120;i++){
  const health=await (await fetch('http://127.0.0.1:8080/api/v1/health')).json();
  const devices=await (await fetch('http://127.0.0.1:8080/api/v1/derived/devices')).json();
  if(health.processing.backlog===0 && devices.length===2)return;
  await new Promise(r=>setTimeout(r,500));
 }
 throw new Error('Recorded devices were not processed');
})().catch(e=>{console.error(e);process.exitCode=1;});
JS
WEB_SMOKE_URL=http://127.0.0.1:5173 WEB_SMOKE_API_URL=http://localhost:8080 \
  node scripts/test-web-smoke.cjs
