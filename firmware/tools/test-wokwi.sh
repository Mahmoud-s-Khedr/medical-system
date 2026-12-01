#!/usr/bin/env bash
set -euo pipefail
: "${WOKWI_CLI_TOKEN:?Set a Wokwi CI token before running simulations}"
: "${RAW_TEST_DEVICE_ID:?Set the factory-MAC-derived simulator device ID}"
# Configure Wi-Fi and MQTT local headers first. Simulator networking must reach
# this same broker; Wokwi gateway setup is environment-specific.
cd "$(dirname "$0")/.."
mkdir -p native/build/captures
MQTT_HOST=${MQTT_HOST:-localhost}
MQTT_PORT=${MQTT_PORT:-1883}
CAPTURE_PID=
cleanup() { if [[ -n "$CAPTURE_PID" ]]; then kill "$CAPTURE_PID" 2>/dev/null || true; wait "$CAPTURE_PID" 2>/dev/null || true; fi; }
trap cleanup EXIT
capture() {
  local simulation=$1 name=$2
  shift 2
  mosquitto_sub -h "$MQTT_HOST" -p "$MQTT_PORT" -V mqttv311 -q 0 -t "health/$RAW_TEST_DEVICE_ID/raw" > "native/build/captures/$name.jsonl" &
  CAPTURE_PID=$!
  sleep 1
  kill -0 "$CAPTURE_PID"
  timeout 360s wokwi-cli "$simulation" "$@" --timeout 61000 --timeout-exit-code 0 > "native/build/captures/$name-console.log"
  cleanup
  CAPTURE_PID=
}
capture . nominal
python3 tools/validate_capture.py native/build/captures/nominal.jsonl --nominal > native/build/captures/nominal-summary.json
idf.py -C native -B "$PWD/native/build-faults" -DIDF_TARGET=esp32s3 -DSDKCONFIG="$PWD/native/sdkconfig.faults.generated" -DSDKCONFIG_DEFAULTS="$PWD/native/sdkconfig.defaults;$PWD/native/sdkconfig.faults" build
FAULT_SIM="$PWD/native/build-faults/simulation"
mkdir -p "$FAULT_SIM"
cp diagram.json scenarios/failures.yaml "$FAULT_SIM/"
ln -sfn ../../../chips "$FAULT_SIM/chips"
python3 - "$FAULT_SIM/wokwi.toml" <<'PYCONFIG'
import sys
text=open('wokwi.toml').read().replace('native/build/flasher_args.json','../flasher_args.json').replace('native/build/medical_raw.elf','../medical_raw.elf')
open(sys.argv[1],'w').write(text)
PYCONFIG
capture "$FAULT_SIM" faults --scenario failures.yaml
python3 tools/validate_faults.py native/build/captures/faults.jsonl > native/build/captures/faults-summary.json
