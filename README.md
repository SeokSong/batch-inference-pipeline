# Batch Inference Pipeline

A sentiment-analysis service that groups single requests into batches before calling the model. On one
CPU-only machine, batches of 32 raise full-pipeline throughput **3.8x** over one request at a time.

![Architecture: a client calls the Go API, which checks a Redis cache and queues new requests in Redis. A Go worker batches them, calls the Python model server and saves the results to Redis. Results: 3.8x throughput, 231 ms p99 at 100 requests/s, 0 failed requests.](docs/architecture.webp)

## How it works

1. The **API** (Go) checks the cache. On a hit it answers right away; otherwise it queues the request in
   Redis and returns an ID.
2. The **worker** (Go) collects a batch and sends it to the model server in one call.
3. The **model server** (Python, FastAPI) runs DistilBERT on the whole batch.
4. The worker saves the results to Redis, and the client fetches its result by ID.

- **Batching:** the worker takes up to 32 requests, or whatever arrives within 100 ms of the first one.
- **Cache:** results are stored for 24 hours under a SHA-256 hash of the input text.
- **Retries:** a request is retried up to 3 times when the model server returns an error.

| Folder | What it holds |
|---|---|
| `batch_model_inference/load-balancer` | The API |
| `batch_model_inference/worker` | Batching, retries and saving results |
| `batch_model_inference/model-server` | DistilBERT behind FastAPI |
| `batch_model_inference/producer` | Test data, and a script that queues it directly |
| `benchmarks` | Benchmark script, load generator and raw results |
| `queue` | A separate, earlier exercise: a basic Redis task queue |

## Results

Apple M3 Pro, CPU only, with every process and the load generator on the same machine. Inputs are short
reviews of about 14 tokens. Figures are medians of 3 runs unless noted.

| Test | One at a time | Batches of 32 | Gain |
|---|---|---|---|
| Model server alone | 94 inputs/s | 467 inputs/s | **5.0x** |
| Full pipeline, draining 1,500 queued requests | 97 req/s | 368 req/s | **3.8x** |

End-to-end latency, from sending the request to seeing its result saved, with no cache hits:

| Load | Median p50 | Median p99 | Runs | Slowest run's p99 |
|---|---|---|---|---|
| 100 req/s | 139 ms | 231 ms | 3 | 264 ms |
| 200 req/s | 161 ms | 239 ms | 8 | 2.8 s |
| 250 req/s | 143 ms | 206 ms | 8 | 5.0 s |

Each run lasted 30 s and no request failed. Three of the 16 runs at 200 and 250 req/s were far slower
than the rest (p99 of 1.8 to 5.0 s). Other apps were open, but the cause is not confirmed.

- **API:** accepts and queues about 18,000 req/s with 50 clients, p99 about 4 ms. This is not the
  inference rate.
- **Cache:** a hit takes 0.6 ms at the median, against about 135 ms for a full uncached request. The
  hit rate depends entirely on how often inputs repeat.

### Two bugs the benchmarks found

| Bug | Before | After |
|---|---|---|
| The model call had no `batch_size`, so batches still ran one input at a time | 98 req/s | 368 req/s |
| go-redis rounds `BRPOP` timeouts under 1 s up to 1 s, so partial batches waited about 1 s, not 100 ms | 5 requests done in 1.1 s | 0.16 s |

The 98 req/s includes about 1 s of that waiting at the end of a 15 s run; without it the rate would be
about 105.

Raw output: [before](benchmarks/results/before.txt), [after](benchmarks/results/after.txt).

## Run it

Needs Go, Python 3.11 and Redis 6 or later. Start each in its own terminal, from the repo root:

```bash
redis-server
```
```bash
cd batch_model_inference/model-server && pip install -r requirements.txt && uvicorn main:app --port 8000
```
```bash
go run ./batch_model_inference/load-balancer
```
```bash
go run ./batch_model_inference/worker
```

Then send a request, and use the returned `request_id` to get the result:

```bash
curl -X POST localhost:8080/inference -d '{"input": "I love this phone"}'
```
```bash
curl localhost:8080/results/<request_id>
```

## Reproduce the benchmarks

Stop anything on ports 6379, 8000 and 8080 first. The script starts and stops its own services. It also
needs `pip install requests`.

```bash
benchmarks/run.sh
```
```bash
REF=d510e78 benchmarks/run.sh
```

The second command runs a shorter set against the code before the two fixes. Set `MAX_BATCH_SIZE` (1 to
32) on the worker to try other batch sizes.

## Known limits

- **A worker crash can lose up to 32 requests.** `BRPOP` removes them from the queue before the work is
  done.
- **Retries have no backoff.** If the model server is down, a request uses up its 3 retries almost
  instantly and is marked `failed`.
- **One model server is the bottleneck**, so adding workers barely raises throughput.
- **`avg_latency_ms` in `/metrics/`** is batch model time divided by batch size, not what a client waits.
- **Everything runs on localhost.** Addresses are hardcoded.
