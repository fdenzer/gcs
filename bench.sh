#! /usr/bin/env bash
set -eEo pipefail

# -E above makes this trap fire for failures inside functions and subshells too, not just at the top level.
trap 'echo -e "\033[33;5mBenchmark failed on bench.sh:$LINENO\033[0m"' ERR

# Everything below runs from the root of the source tree, wherever this script lives, whatever the tree is named and
# wherever the script is run from.
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
cd "$ROOT"

# The same experiment flag the documented benchmark commands carry, set here so both runs and anything added later get
# it without repeating it.
export GOEXPERIMENT=simd

# Results go to a timestamped file under bench/ so each run can be compared against the ones before it. The raw output
# is kept verbatim, prefixed with enough context (version, commit, dirty state) to tell what produced the numbers.
OUT_DIR="$ROOT/bench"
mkdir -p "$OUT_DIR"
STAMP=$(date +%Y%m%d-%H%M%S)
LOG="$OUT_DIR/bench-$STAMP.log"

{
	echo "# gcs benchmarks, $STAMP"
	go version
	GIT_DIR=$(git -C "$ROOT" rev-parse --git-dir 2>/dev/null || true)
	if [ -n "$GIT_DIR" ]; then
		echo "# commit: $(git -C "$ROOT" rev-parse --short HEAD)$(git -C "$ROOT" status --short | head -1 | grep -q . && echo ' (dirty)')"
	fi
	echo
} >"$LOG"

# Each run's full output is appended to the log as it goes, and echoed to the console, so a failing run still leaves
# whatever it produced behind. tee is fed from a captured stream rather than a pipe into the benchmark itself, so a
# broken pipe here can never signal the go process.
run() {
	echo -e "\033[33m$1...\033[0m" >&2
	shift
	"$@" > >(tee -a "$LOG") 2>&1
}

run "model benchmarks" go test ./model/gurps -run '^$' -bench . -benchmem
run "headless UI benchmarks" go test ./ux -run '^$' -bench '^Benchmark(Sheet|PageList|NameablesPanel)' -benchmem -benchtime 2s

echo "Results saved to $LOG" >&2
