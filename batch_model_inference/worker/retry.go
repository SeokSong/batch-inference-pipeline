package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

func handle_failure(ctx context.Context, rdb *redis.Client, requestID string, errorMsg string) {
	metadataKey := fmt.Sprintf("request:%s", requestID)

	retryCount, err := rdb.HGet(ctx, metadataKey, "retry_count").Int()

	if err != nil {
		retryCount = 0
	}

	maxRetries, err := rdb.HGet(ctx, metadataKey, "max_retries").Int()
	if err != nil {
		maxRetries = 3 // default fallback
	}

	if retryCount < maxRetries {
		newRetryCount := retryCount + 1

		err := rdb.HSet(ctx, metadataKey,
			"status", "retrying",
			"retry_count", newRetryCount,
			"last_error", errorMsg,
		).Err()

		if err != nil {
			log.Printf("Error updating retry metadata: %v", err)
			return
		}

		rdb.LPush(ctx, "request_queue", requestID).Err()
		log.Printf("Request %s failed, queued for retry (%d/%d): %s",
			requestID, newRetryCount, maxRetries, errorMsg)
	} else {
		rdb.HSet(ctx, metadataKey,
			"status", "failed",
			"error", errorMsg,
			"failed_at", time.Now().Format(time.RFC3339),
		).Err()

		log.Printf("Request %s FAILED permanently after %d retries: %s",
			requestID, maxRetries, errorMsg)
	}

}