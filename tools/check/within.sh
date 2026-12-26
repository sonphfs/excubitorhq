#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# Fails if tests take longer than a limit.
#
# usage: within.sh LIMIT PACKAGE [TESTS]
#
# A busy machine makes tests slower and never faster, so one run of three
# within the limit is enough. Only a timeout is run again, never a failed test.
set -eu

for run in 1 2 3; do
	echo "run $run: ${3:-all tests} of $2 within $1"
	if out=$(${GO:-go} test -count=1 -timeout "$1" -run "${3:-.}" "$2" 2>&1); then
		echo "$out"
		exit 0
	fi
	echo "$out"
	if echo "$out" | grep -q -e '--- FAIL'; then
		exit 1
	fi
	if ! echo "$out" | grep -q '^panic: test timed out'; then
		exit 1
	fi
done
exit 1
