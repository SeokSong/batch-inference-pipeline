"""Model-server throughput at batch size 1 vs 32, over HTTP, one client."""
import json
import statistics
import sys
import time

import requests

URL = "http://localhost:8000/predict_batch"
inputs = [x["input"] for x in json.load(open(sys.argv[1]))][:640]
session = requests.Session()


def run(batch):
    start = time.perf_counter()
    for i in range(0, len(inputs), batch):
        session.post(URL, json={"inputs": inputs[i:i + batch]}).raise_for_status()
    return len(inputs) / (time.perf_counter() - start)


run(32)  # warm up
rates = {1: [], 32: []}
for rep in range(3):
    for batch in ((1, 32) if rep % 2 == 0 else (32, 1)):
        rates[batch].append(run(batch))
for batch, r in rates.items():
    print(f"batch={batch}: median {statistics.median(r):.1f} items/s (runs: {', '.join(f'{x:.1f}' for x in r)})")
print(f"speedup: {statistics.median(rates[32]) / statistics.median(rates[1]):.2f}x")
