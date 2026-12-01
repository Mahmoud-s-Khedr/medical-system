#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
TEST_BUILD=$(mktemp -d)
trap 'rm -rf "$TEST_BUILD"' EXIT
clang++ -std=c++17 -Wall -Wextra -Werror -fsanitize=address,undefined -I native/main native/main/raw.cpp native/tests/core_test.cpp -o "$TEST_BUILD/core"
"$TEST_BUILD/core" > "$TEST_BUILD/fixture.jsonl"
python3 - "$TEST_BUILD/fixture.jsonl" <<'PY'
import json,sys
b=json.loads(open(sys.argv[1]).read())
assert b['schema_version']==1 and b['sequence']==14
assert b['session_id']=='0123456789abcdef0123456789abcdef'
assert b['records'][2]['raw']==-128 and b['end_us']==5000000000
assert b['records'][1]['red']==0x12345 and b['records'][1]['ir']==0x26789
PY
clang -std=c11 -Wno-unknown-attributes -Wall -Wextra -Wno-unused-function -fsanitize=address,undefined native/tests/ppg_model_test.c -o "$TEST_BUILD/model"
"$TEST_BUILD/model"
clang++ -std=c++17 -Wall -Wextra -Werror -fsanitize=address,undefined -I native/tests/mocks -I native/main native/main/raw.cpp native/main/max30102.cpp native/tests/ppg_driver_test.cpp -o "$TEST_BUILD/ppg-driver"
"$TEST_BUILD/ppg-driver"
python3 -m unittest discover -s native/tests -p 'test_*.py'
echo 'Host checks passed'
