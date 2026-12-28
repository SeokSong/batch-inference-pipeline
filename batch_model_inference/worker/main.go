package main

import (
	"context"     
    "log"           
    "time" 

	"github.com/redis/go-redis/v9"
)

const (
    MaxBatchSize = 32
    MaxWaitTime  = 100 * time.Millisecond
)

func main() {
	ctx := context.Background()
    rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	
	log.Println("Worker starting...")

	for {
		batch := collect_batch(ctx, rdb, MaxBatchSize, MaxWaitTime)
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