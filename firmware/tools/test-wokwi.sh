#!/usr/bin/env bash
set -euo pipefail
: "${WOKWI_CLI_TOKEN:?Set a Wokwi CI token before running simulations}"
cd "$(dirname "$0")/.."
mkdir -p native/build/captures
timeout 360s wokwi-cli . --timeout 61000 --timeout-exit-code 0 --serial-log-file native/build/captures/nominal.jsonl > native/build/captures/nominal-console.log
python3 tools/validate_capture.py native/build/captures/nominal.jsonl --nominal > native/build/captures/nominal-summary.json
# Fault firmware is a separate build: production configuration stays unchanged.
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
timeout 360s wokwi-cli "$FAULT_SIM" --scenario failures.yaml --timeout 61000 --timeout-exit-code 0 --serial-log-file native/build/captures/faults.jsonl > native/build/captures/faults-console.log
python3 tools/validate_faults.py native/build/captures/faults.jsonl > native/build/captures/faults-summary.json
