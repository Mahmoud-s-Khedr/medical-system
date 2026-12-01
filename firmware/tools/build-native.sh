#!/usr/bin/env bash
set -euo pipefail
: "${IDF_PATH:?Source ESP-IDF v5.5 export.sh first}"
if [[ $(git -C "$IDF_PATH" describe --tags --exact-match HEAD) != v5.5 ]] || [[ -n $(git -C "$IDF_PATH" status --porcelain --untracked-files=no) ]]; then
  echo 'A clean ESP-IDF checkout at release tag v5.5 is required' >&2
  exit 1
fi
cd "$(dirname "$0")/../native"
idf.py -DIDF_TARGET=esp32s3 build
