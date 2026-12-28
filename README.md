# batch-inference-pipeline

A sentiment-analysis service that groups individual requests into batches before calling the model.
Go handles the API and the worker, Redis holds the queue, cache and results, and a Python server runs
DistilBERT.

```
client -> API (Go, :8080) -> Redis queue -> worker (Go) -> model server (FastAPI, :8000)
              |                                |
              +---- Redis: cache, status, results
```

- **Batching:** the worker takes up to 32 requests, or whatever arrives within 100 ms of the first one.
- **Cache:** results are stored for 24 hours under a SHA-256 hash of the input text.
- **Retries:** a request is retried up to 3 times when the model server returns an error.

`queue/` is a separate, earlier exercise: a basic Redis task queue.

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
