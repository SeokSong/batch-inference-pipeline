package main

import (
	"context"
	"log"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// How long to block for the first request before checking again.
const idleWait = time.Second

// pop blocks for up to wait for one request ID. It sends BRPOP directly because
// go-redis's BRPop rounds any timeout under 1s up to 1s. Fractional timeouts
// need Redis 6 or later.
func pop(ctx context.Context, rdb *redis.Client, wait time.Duration) (string, error) {
	// A timeout of 0 would block forever.
	if wait < time.Millisecond {
		wait = time.Millisecond
	}
	timeout := strconv.FormatFloat(wait.Seconds(), 'f', 3, 64)
	result, err := rdb.Do(ctx, "BRPOP", "request_queue", timeout).StringSlice()
	if err != nil {
		return "", err
	}
	return result[1], nil
}

// collect_batch waits for a first request, then collects more until the batch is
// full or maxWait has passed since the first one was picked up.
func collect_batch(ctx context.Context, rdb *redis.Client, maxBatch int, maxWait time.Duration) []string {
	batch := []string{}
	wait := idleWait
	var deadline time.Time

	for len(batch) < maxBatch {
		requestID, err := pop(ctx, rdb, wait)
		if err == redis.Nil {
			break
		}
		if err != nil {
			log.Printf("Error popping from queue: %v", err)
			break
		}
		batch = append(batch, requestID)

		if len(batch) == 1 {
			deadline = time.Now().Add(maxWait)
		}
		wait = time.Until(deadline)
		if wait <= 0 {
			break
		}
	}
	return batch
}
