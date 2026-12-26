#!/bin/bash
# Runs a command and shows the end of its output in the summary of the workflow
# if it fails: reading the log itself takes a GitHub account.
# Usage: report.sh title command...
set -o pipefail
title=$1
shift
"$@" 2>&1 | tee "$RUNNER_TEMP/report.txt" && exit
# Without the noise of successes and of Go's own stack frames.
report=$(grep -vE '^ok |no test files|hostedtoolcache|^  (net/http|testing|runtime)' "$RUNNER_TEMP/report.txt" | head -c 30000)
report=${report//'%'/'%25'}
report=${report//$'\r'/}
echo "::error title=$title::${report//$'\n'/'%0A'}"
exit 1
