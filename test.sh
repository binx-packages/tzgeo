#!/bin/sh
# Runs the package's tests with coverage: ./test.sh [binx test arguments]
#
# Every line must run (100%).
set -eu
cd "$(dirname "$0")"

binx test --timeout 60 --coverage --min 100 "$@"
