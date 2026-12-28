package main

import (
    "bytes"
    "encoding/json"
    "fmt"
    "io"
    "net/http"
)

// Structs to match your Python server's API

type BatchRequest struct {
    Inputs []string `json:"inputs"`
}

type PredictionResult struct {
    Label string  `json:"label"`
    Score float64 `json:"score"`
}

type BatchResponse struct {
    Results    []PredictionResult `json:"results"`
    LatencyMs  float64           `json:"latency_ms"`
}

func callModelServer(inputs []string) ([]PredictionResult, error) {
	reqBody := BatchRequest {
		Inputs: inputs,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("error marshalling request %v", err)
	}

	resp, err := http.Post(
		"http://localhost:8000/predict_batch",
		"application/json",
		bytes.NewBuffer(jsonData),
	)

	if err != nil {
		return nil, fmt.Errorf("error calling model server: %v", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != 200{ 
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("model server returned %d: %s", resp.StatusCode, string(body))
	}

	var batchResp BatchResponse
	if err := json.NewDecoder(resp.Body).Decode(&batchResp); err != nil {
		return nil, fmt.Errorf("error decoding response: %v", err)
	}

	return batchResp.Results, nil
}