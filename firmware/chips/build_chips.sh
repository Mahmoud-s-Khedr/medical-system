#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

for chip in max30205 ad8232 max30102; do
  echo "Compiling ${chip}.chip.c -> ${chip}.chip.wasm"
  clang --target=wasm32 -O2 -nostdlib \
    -Wl,--no-entry \
    -Wl,--export-dynamic \
    -Wl,--export-table \
    -Wl,--allow-undefined \
    -o "${chip}.chip.wasm" "${chip}.chip.c"
done

ls -lh *.chip.wasm
