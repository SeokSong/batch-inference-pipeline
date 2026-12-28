package main

import (
	"context"
	"log"
	"time"



	"github.com/redis/go-redis/v9"
)

func collect_batch(ctx context.Context, rdb *redis.Client, maxBatch int, maxWait time.Duration) []string {
	batch := []string{}
	deadline := time.Now().Add(maxWait)

	for len(batch) < maxBatch {
		remaining := time.Until(deadline)

		if remaining <= 0 {
			break
		}

		result, err := rdb.BRPop(ctx, remaining, "request_queue").Result()
		if err == redis.Nil {
			break
		}
		if err != nil {
			log.Printf("Error popping from queue :%v", err)
			break
		}
		requestID := result[1]
		batch = append(batch, requestID)
	}
	return batch
}
