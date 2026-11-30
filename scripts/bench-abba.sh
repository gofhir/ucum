#!/usr/bin/env bash
# Validación de benchmarks del plan 019 (docs/plans/019-exact-cost.md, 3c): corre
# los benchmarks de internal/engine y de internal/decimal en dos árboles, el de
# main (extraído con `git archive main | tar -x -C <carpeta>`, sin git worktree)
# y este, en orden ABBA (main, rama, rama, main, ...), y compara con benchstat.
#
# Uso: scripts/bench-abba.sh <árbol de main> <corridas por lado> <salida> [benchstat]
#
# Cada corrida es -count=1 -benchtime=1s -benchmem, en la misma máquina. Las
# salidas crudas quedan en <salida>.main.txt y <salida>.branch.txt, y la
# comparación en <salida>. Los benchmarks de camino grande y chico de decimal
# (BenchmarkSmall, BenchmarkBig) se copian al árbol de main, donde el código es
# el de antes del plan.
set -euo pipefail

main_tree=${1:?main tree}
runs=${2:?runs per side}
out=${3:?output}
benchstat=${4:-benchstat}
repo=$(cd "$(dirname "$0")/.." && pwd)

cp "$repo/internal/decimal/ops_bench_test.go" "$main_tree/internal/decimal/"
cp "$repo/internal/engine/benchmark_test.go" "$main_tree/internal/engine/"

: > "$out.main.txt"
: > "$out.branch.txt"

bench() { # bench <árbol> <archivo>
	(cd "$1" && go test -run '^$' -bench . -benchmem -count=1 -benchtime=1s ./internal/engine/ &&
		go test -run '^$' -bench 'BenchmarkSmall|BenchmarkBig' -benchmem -count=1 -benchtime=1s ./internal/decimal/) >> "$2"
}

i=0
while [ "$i" -lt "$runs" ]; do
	# Un bloque ABBA da dos corridas por lado.
	bench "$main_tree" "$out.main.txt"
	bench "$repo" "$out.branch.txt"
	bench "$repo" "$out.branch.txt"
	bench "$main_tree" "$out.main.txt"
	i=$((i + 2))
done

"$benchstat" "$out.main.txt" "$out.branch.txt" > "$out" 2>&1 || true
