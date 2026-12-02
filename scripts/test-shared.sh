#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
TEST_DIR=$(mktemp -d)
trap 'rm -rf "$TEST_DIR"' EXIT
pnpm --filter @medical/shared exec tsc --noEmit false --module commonjs --moduleResolution node --outDir "$TEST_DIR"
SHARED_TEST_BUILD="$TEST_DIR" node --test packages/shared/tests/derived.cjs
