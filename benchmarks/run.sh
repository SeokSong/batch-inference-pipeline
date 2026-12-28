#!/usr/bin/env bash
# Benchmarks the pipeline on one machine and prints the raw results.
#
#   benchmarks/run.sh                 benchmark the working tree (about 8 minutes)
#   REF=d510e78 benchmarks/run.sh     short run against an older commit
#   ONLY="partial latency" benchmarks/run.sh    only some parts
#                                     (model drain partial latency cache api)
#
# Starts its own Redis, model server, API and worker, and stops them at the end.
# Needs redis-server 6+, Go, and the model server's Python requirements plus `requests`.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
DATA="$ROOT/batch_model_inference/producer/data"
TMP=$(mktemp -d)
SRC="$ROOT"
PIDS=()
WORKER=""

cleanup() {
  for p in $WORKER ${PIDS[@]+"${PIDS[@]}"}; do kill "$p" 2>/dev/null || true; done
  wait 2>/dev/null || true
  rm -rf "$TMP"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

# The script flushes Redis between runs, so never touch one it did not start.
for port in 6379 8000 8080; do
  if lsof -nP -iTCP:$port -sTCP:LISTEN >/dev/null 2>&1; then
    echo "Port $port is in use. Stop what is running there first." >&2
    exit 1
  fi
done

if [ -n "${REF:-}" ]; then
  mkdir "$TMP/src"
  git -C "$ROOT" archive "$REF" | tar -x -C "$TMP/src"
  SRC="$TMP/src"
fi

(cd "$SRC" && go build -o "$TMP/worker" ./batch_model_inference/worker && go build -o "$TMP/api" ./batch_model_inference/load-balancer)
(cd "$ROOT" && go build -o "$TMP/loadgen" ./benchmarks/loadgen)

redis-server --port 6379 --save "" --appendonly no --dir "$TMP" >"$TMP/redis.log" 2>&1 & PIDS+=($!)
(cd "$SRC/batch_model_inference/model-server" && exec python3 -m uvicorn main:app --port 8000 --log-level warning) >"$TMP/model.log" 2>&1 & PIDS+=($!)
for _ in $(seq 120); do curl -sf localhost:8000/health >/dev/null && break; sleep 1; done
curl -sf localhost:8000/health >/dev/null || { tail "$TMP/model.log" >&2; exit 1; }
"$TMP/api" >"$TMP/api.log" 2>&1 & PIDS+=($!)

start_worker() {
  redis-cli flushall >/dev/null
  MAX_BATCH_SIZE=$1 "$TMP/worker" >"$TMP/worker.log" 2>&1 & WORKER=$!
  sleep 1.5
}
stop_worker() { kill "$WORKER"; wait "$WORKER" 2>/dev/null || true; WORKER=""; }
load() { "$TMP/loadgen" -data "$DATA/test_inputs_5000.json" "$@"; }

PARTS="model drain partial latency cache api"
[ -n "${REF:-}" ] && PARTS="model drain partial"
PARTS=${ONLY:-$PARTS}
want() { case " $PARTS " in *" $1 "*) return 0 ;; esac; return 1; }

echo "commit: ${REF:-$(git -C "$ROOT" rev-parse --short HEAD) plus working tree}"
echo "machine: $(sysctl -n machdep.cpu.brand_string 2>/dev/null || uname -m), date: $(date +%F)"

if want model; then
echo; echo "## Model server, batch 1 vs 32"
python3 "$ROOT/benchmarks/model_batch.py" "$DATA/test_inputs_5000.json"
fi

if want drain; then
echo; echo "## Pipeline throughput: time to drain 1,500 queued requests"
SIZES="1 32"; [ -n "${REF:-}" ] && SIZES="32"
for rep in 1 2 3; do for size in $SIZES; do
  start_worker "$size"; echo -n "max_batch=$size "; load -mode drain -n 1500; stop_worker
done; done
fi

if want partial; then
echo; echo "## Partial batch: 5 requests at once to an idle worker"
for rep in 1 2 3 4 5; do
  # A fresh worker flushes Redis, so repeats cannot hit the cache.
  start_worker 32; load -mode e2e -rate 250 -dur 20ms | grep "(all)"; stop_worker
done
fi

if want latency; then
echo; echo "## End-to-end latency at a fixed request rate, 30 s each"
for rep in $(seq "${LATENCY_REPS:-3}"); do for rate in ${RATES:-100 200 250}; do
  start_worker 32; load -mode e2e -rate $rate -dur 30s; stop_worker
done; done
fi

if want cache; then
echo; echo "## Cache, dataset with 493 unique texts in 5,000 requests"
for rep in 1 2; do
  start_worker 32
  "$TMP/loadgen" -data "$DATA/test_inputs_5000_dupes.json" -mode e2e -unique=false -rate 200 -dur 25s
  stop_worker
done
fi

if want api; then
echo; echo "## API accept rate, 50 clients, worker stopped (queued, not processed)"
for rep in 1 2 3; do redis-cli flushall >/dev/null; load -mode ingest -c 50 -n 50000; done
fi
