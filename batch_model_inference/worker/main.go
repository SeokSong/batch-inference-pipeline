package main

import (
	"context"     
	"log"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	DefaultMaxBatchSize = 32 // the model server rejects larger batches
	MaxWaitTime         = 100 * time.Millisecond
)

// maxBatchSize reads MAX_BATCH_SIZE (1-32) so benchmarks can compare batch sizes.
func maxBatchSize() int {
	v := os.Getenv("MAX_BATCH_SIZE")
	if v == "" {
		return DefaultMaxBatchSize
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > DefaultMaxBatchSize {
		log.Fatalf("MAX_BATCH_SIZE must be between 1 and %d, got %q", DefaultMaxBatchSize, v)
	}
	return n
}

func main() {
	ctx := context.Background()
    rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	
	batchSize := maxBatchSize()
	log.Printf("Worker starting (max batch %d, max wait %s)...", batchSize, MaxWaitTime)

	for {
		batch := collect_batch(ctx, rdb, batchSize, MaxWaitTime)
		if len(batch) == 0 {
            // No requests available, try again
            continue
        }
        log.Printf("Collected batch of %d requests: %v", len(batch), batch)

		metadataList := grab_meta_data(ctx, rdb, batch)
		
		inputs := []string{}

        for _, metadata := range metadataList {
            inputs = append(inputs, metadata["input"])
        }
		start := time.Now()
		results, err := callModelServer(inputs)
		latencyMs := time.Since(start).Milliseconds()
		if err != nil {
            log.Printf("Model server error: %v", err)
			for _, metadata := range metadataList {
                handle_failure(ctx, rdb, metadata["request_id"], err.Error())
            }
            continue
        }

		rdb.IncrBy(ctx, "metrics:requests_processed", int64(len(batch)))
        rdb.IncrBy(ctx, "metrics:total_latency_ms", latencyMs)
        
        log.Printf("Processed %d requests in %dms (avg: %.2fms)", 
            len(batch), latencyMs, float64(latencyMs)/float64(len(batch)))
	
		
		for i, metadata := range metadataList {
            requestID := metadata["request_id"]
            cacheKey := metadata["cache_key"]
            result := results[i]
            
			log.Printf("Request %s: %s (%.2f)", requestID, result.Label, result.Score)

            // Update results store
            // Write to cache
			log.Printf("Request %s: %s (%.2f)", requestID, result.Label, result.Score)
			write_result_store(ctx, rdb, requestID, result)
			write_metadata(ctx, rdb, cacheKey, result)

        }


	}
}