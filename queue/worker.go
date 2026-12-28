package main

import ( 
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/redis/go-redis/v9"
)

func executeTask(taskID string, taskType string, data map[string]interface{}) error {
    switch taskType {
    case "send_email":
        time.Sleep(2 * time.Second)  // Simulate work
        if rand.Float32() < 0.1 {    // 10% failure rate
            return fmt.Errorf("SMTP connection failed")
        }
        return nil
        
    case "process_image":
        time.Sleep(5 * time.Second)  // Longer task
        if rand.Float32() < 0.2 {    // 20% failure rate
            return fmt.Errorf("image corrupted")
        }
        return nil
        
    case "generate_report":
        time.Sleep(3 * time.Second)
        return nil  // Always succeeds
        
    default:
        return fmt.Errorf("unknown task type: %s", taskType)
    }
}

func main(){
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})

	for {
		result, err := rdb.BRPop(ctx, 0, "tasks").Result()
		if err != nil {
			log.Printf("Error popping task: %v", err)
			continue
		}
		
		taskID := result[1]
		metadataKey := fmt.Sprintf("task:%s:metadata", taskID)

		metadata, err := rdb.HGetAll(ctx, metadataKey).Result()
		if err != nil {
			log.Printf("Error geting meta data: %v", err)
		}

		err = rdb.HSet(ctx, metadataKey, 
		"status", "processing",
		"started_at", time.Now().Format(time.RFC3339),
		).Err()  
		if err != nil {
			log.Printf("Error updating status: %v", err)
			continue  // Skip this task and move to next
		}

		taskType :=metadata["task_type"]

		var taskData map[string]interface{}
		if err := json.Unmarshal([]byte(metadata["data"]), &taskData); err != nil {
			log.Printf("Error unmarshaling task data: %v", err)
			continue
		}
		log.Printf("Executing task %s of type %s", taskID, taskType)
		err = executeTask(taskID, taskType, taskData)
		
		if err != nil {
			log.Printf("Task %s failed: %v", taskID, err)
			rdb.HSet(ctx, metadataKey, 
			"status", "failed",
			"error", err.Error(),
			"completed_at", time.Now().Format(time.RFC3339),
		)
		} else {
			log.Printf("Task %s completed successfully", taskID)
			rdb.HSet(ctx, metadataKey, 
			"status", "completed",
			"completed_at", time.Now().Format(time.RFC3339),
		)
		}

	}

}