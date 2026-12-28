package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"fmt"
	"io"

	"github.com/redis/go-redis/v9"
	"github.com/google/uuid"
)

type TaskInfo struct {
	TaskType string `json:"task_type"`
	Data map[string]interface{} `json:"data"`
	JobID       string                 `json:"job_id,omitempty"`
	CreatedAt   string                 `json:"created_at,omitempty"` // ISO8601
}

// add somewhere at package scope
func printError(msg, details string) {
  fmt.Fprintln(os.Stderr, msg+":", details)
  os.Exit(1)
}

func main() {
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})

	fpath := "data/payload.json"
	f, err := os.Open(fpath)
	if err != nil {
		printError("opening payload", err.Error())
	}
	defer f.Close()
	var tasks []TaskInfo
	data, err := io.ReadAll(f)
	if err != nil {
		printError("reading payload", err.Error())
	}
	if len(bytes.TrimSpace(data)) == 0 {
		printError("empty payload", "no tasks found")
	}

	// First, try to unmarshal as a JSON array (common case)
	if err := json.Unmarshal(data, &tasks); err == nil {
		// success
	} else {
		// Fall back to streaming decode for NDJSON or concatenated JSON objects
		dec := json.NewDecoder(bytes.NewReader(data))
		for {
			var t TaskInfo
			if err := dec.Decode(&t); err == io.EOF {
				break
			} else if err != nil {
				printError("Error parsing tasks", err.Error())
			}
			tasks = append(tasks, t)
		}
	}
	

	for _, t := range tasks {
		if t.JobID == "" {
			t.JobID = uuid.New().String()
		}
		payload, err := json.Marshal(t)
		if err != nil {
			printError("marshaling task", err.Error())
		}
		metadataKey := fmt.Sprintf("task:%s:metadata", t.JobID)
		err = rdb.HSet(ctx, metadataKey, 
		"status", "submitted",
		"task_type", t.TaskType,
		"data", string(payload),
		"created_at", t.CreatedAt,
		).Err()  
		if err != nil {
			printError("storing metadata", err.Error())
		}
		err = rdb.LPush(ctx, "tasks", t.JobID).Err()
		if err != nil {
			printError("pushing to queue", err.Error())
		}
	}
	rdb.Close()
}





