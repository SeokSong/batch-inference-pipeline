package main 

import (
	"context"
	"log"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"net/http"
	"crypto/sha256"
	
	"github.com/redis/go-redis/v9"
	"github.com/google/uuid"
)

var (
	ctx = context.Background()
	rdb *redis.Client
)

type InferenceRequest struct {
	Input string `json:"input"`
}

type InferenceResponse struct {
	RequestID string `json:"request_id"`
	Status string `json:"status"`
}

func init() {
	rdb = redis.NewClient(&redis.Options{Addr: "localhost:6379"})
}

func main() {
	http.HandleFunc("/inference", handleInference)
	http.HandleFunc("/results/", handleResults)
	http.HandleFunc("/metrics/", handleMetrics)
	

	log.Println("Load Balancer running on :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func handleInference(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed" , 405)
		return
	}

	var req InferenceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Bad Request", 400)
		return 
	}
	h := sha256.New()
	h.Write([]byte(req.Input))
	cacheKey := hex.EncodeToString(h.Sum(nil))


	result, err := rdb.Get(ctx, cacheKey).Result()
	if err == redis.Nil {
		// Cache miss
		rdb.Incr(ctx, "metrics:cache_misses")
		requestID := uuid.New().String()
		
		metadataKey := fmt.Sprintf("request:%s", requestID)
		err = rdb.HSet(ctx, metadataKey, 
			"status", "pending",
			"input", req.Input,
			"cache_key", cacheKey,
			"created_at", time.Now().Format(time.RFC3339),
			"retry_count", "0",
			"max_retries", "3",
		).Err()  
		if err != nil {
			http.Error(w, "Internal server error", 500)
			log.Printf("Error storing metadata: %v", err)
			return
		}

		err = rdb.LPush(ctx, "request_queue", requestID).Err()
		if err != nil {
            http.Error(w, "Internal server error", 500)
            return
        }

		response := InferenceResponse {
			RequestID: requestID,
			Status: "pending",
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)

	} else if err != nil {
		// Real error
		http.Error(w, "Internal server error", 500)
        log.Printf("Redis error: %v", err)
        return
	} else {
		// Cache hit! result contains the value
		rdb.Incr(ctx, "metrics:cache_hits") 
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
            "result": result,  // This is the string result
            "status": "completed",
            "cached": true,
        })
	}
}

func handleResults(w http.ResponseWriter, r *http.Request) {
	requestID := strings.TrimPrefix(r.URL.Path, "/results/")
	
	if requestID == "" {
		http.Error(w, "Missing request ID", 400)
	}

	metadataKey := fmt.Sprintf("request:%s", requestID)
	metadata, err := rdb.HGetAll(ctx, metadataKey).Result()

	if err != nil {
		http.Error(w, "Internal Server Error", 500)
		log.Printf("Redis Error: %v", err)
		return
	}

	if len(metadata) == 0 {
		http.Error(w, "Page Not found", 404)
	}


	w.Header().Set("Content-Type", "application/json")

	response := map[string]interface{}{
            "requestID": requestID,
            "status": metadata["status"],
	}

	if metadata["status"] == "completed" {
		response["result"] = metadata["result"]
	}
	
	if metadata["status"] == "failed" {
		response["error"] = metadata["error"]
	}

	json.NewEncoder(w).Encode(response)
}

func handleMetrics(w http.ResponseWriter, r *http.Request) {
    // Get metrics from Redis
    processed, _ := rdb.Get(ctx, "metrics:requests_processed").Int()
    cacheHits, _ := rdb.Get(ctx, "metrics:cache_hits").Int()
    cacheMisses, _ := rdb.Get(ctx, "metrics:cache_misses").Int()
    totalLatency, _ := rdb.Get(ctx, "metrics:total_latency_ms").Int()
    
    // Calculate derived metrics
    cacheHitRate := 0.0
    if cacheHits+cacheMisses > 0 {
        cacheHitRate = float64(cacheHits) / float64(cacheHits+cacheMisses) * 100
    }
    
    avgLatency := 0.0
    if processed > 0 {
        avgLatency = float64(totalLatency) / float64(processed)
    }
    
    metrics := map[string]interface{}{
        "requests_processed": processed,
        "cache_hit_rate": fmt.Sprintf("%.2f%%", cacheHitRate),
        "avg_latency_ms": fmt.Sprintf("%.2f", avgLatency),
        "cache_hits": cacheHits,
        "cache_misses": cacheMisses,
    }
    
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(metrics)
}