package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

func write_result_store(ctx context.Context, rdb *redis.Client, requestID string, results PredictionResult) {
	metadataKey := fmt.Sprintf("request:%s", requestID)

	err := rdb.HSet(ctx, metadataKey,
		"status", "completed",
		"result", results.Label,
		"score", results.Score,
		"completed_at", time.Now().Format(time.RFC3339),
	).Err()
	if err != nil {
		log.Printf("Error updating result for %s: %v", requestID, err)
		return
	}
}
