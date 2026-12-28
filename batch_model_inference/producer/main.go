package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type InferenceTask struct {
	Input string `json:"input"`
}

func printError(msg, details string) {
	fmt.Fprintln(os.Stderr, msg+":", details)
	os.Exit(1)
}

func main() {
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})

	fpath := "data/test_inputs.json"
	f, err := os.Open(fpath)
	if err != nil {
		printError("opening payload", err.Error())
	}
	defer f.Close()

	var tasks []InferenceTask
	data, err := io.ReadAll(f)
	if err != nil {
		printError("reading payload", err.Error())
	}
	if len(bytes.TrimSpace(data)) == 0 {
		printError("empty payload", "no tasks found")
	}

	// Parse JSON array
	if err := json.Unmarshal(data, &tasks); err != nil {
		printError("Error parsing tasks", err.Error())
	}

	fmt.Printf("Loaded %d tasks from %s\n", len(tasks), fpath)

	for i, task := range tasks {
		requestID := uuid.New().String()

		// Generate cache key (same as load balancer)
		h := sha256.New()
		h.Write([]byte(task.Input))
		cacheKey := hex.EncodeToString(h.Sum(nil))

		metadataKey := fmt.Sprintf("request:%s", requestID)
		err = rdb.HSet(ctx, metadataKey,
			"status", "pending",
			"input", task.Input,
			"cache_key", cacheKey,
			"created_at", time.Now().Format(time.RFC3339),
			"retry_count", "0",
			"max_retries", "3",
		).Err()
		if err != nil {
			printError("storing metadata", err.Error())
		}

		err = rdb.LPush(ctx, "request_queue", requestID).Err()
		if err != nil {
			printError("pushing to queue", err.Error())
		}

		fmt.Printf("[%d/%d] Queued request %s: \"%s\"\n", i+1, len(tasks), requestID, task.Input)
	}

	rdb.Close()
	fmt.Printf("\n✓ Successfully queued %d requests!\n", len(tasks))
}