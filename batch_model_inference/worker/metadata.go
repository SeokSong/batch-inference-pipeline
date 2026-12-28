package main

import (
	"context"
	"log"
	"time"
	"fmt"

	"github.com/redis/go-redis/v9"
)

func grab_meta_data(ctx context.Context, rdb *redis.Client, batch []string) []map[string]string {
	metadataList := []map[string]string{}

	for _, requestID := range batch {
		metadataKey := fmt.Sprintf("request:%s", requestID)
		metadata, err := rdb.HGetAll(ctx, metadataKey).Result()
		if err != nil {
			log.Printf("Error getting meta data: %v", err)
		}

		err = rdb.HSet(ctx, metadataKey,
			"status", "processing",
			"started_at", time.Now().Format(time.RFC3339),
		).Err()
		if err != nil {
			log.Printf("Error updating status: %v", err)
			continue // Skip this task and move to next
		}

		metadata["request_id"] = requestID
		metadataList = append(metadataList, metadata)
	}
	return metadataList
}

func write_metadata(ctx context.Context, rdb *redis.Client, cacheKey string, result PredictionResult) {
	err := rdb.Set(ctx, cacheKey, result.Label, 24*time.Hour).Err()
	if err != nil {
		log.Printf("Error writing to cache %s: %v", cacheKey, err)
	}
}