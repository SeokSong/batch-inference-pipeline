"""
Test script for the model server.
Run this AFTER starting the model server with: uvicorn main:app --reload

Usage:
    python test.py
"""
import requests
import json

BASE_URL = "http://localhost:8000"

def test_health():
    """Test health check endpoint."""
    print("\n--- Testing /health ---")
    response = requests.get(f"{BASE_URL}/health")
    print(f"Status: {response.status_code}")
    print(f"Body:   {json.dumps(response.json(), indent=2)}")
    assert response.status_code == 200
    assert response.json()["model_loaded"] == True
    print("✓ Health check passed!")

def test_single_predict():
    """Test single prediction endpoint."""
    print("\n--- Testing /predict ---")
    
    test_cases = [
        {"input": "I love this product, it's amazing!"},
        {"input": "This is terrible, I hate it."},
        {"input": "The weather is okay today."},
    ]
    
    for case in test_cases:
        response = requests.post(f"{BASE_URL}/predict", json=case)
        print(f"Input:  {case['input']}")
        print(f"Output: {json.dumps(response.json(), indent=2)}")
        assert response.status_code == 200
        assert response.json()["label"] in ["POSITIVE", "NEGATIVE"]
        print("✓ Passed!\n")

def test_batch_predict():
    """Test batch prediction endpoint - this is what your Go worker will call."""
    print("\n--- Testing /predict_batch ---")
    
    batch = {
        "inputs": [
            "I absolutely love this!",
            "This is the worst experience ever.",
            "Great product, highly recommend.",
            "Terrible service, very disappointed.",
            "It was okay, nothing special.",
        ]
    }
    
    response = requests.post(f"{BASE_URL}/predict_batch", json=batch)
    print(f"Status:  {response.status_code}")
    print(f"Body:    {json.dumps(response.json(), indent=2)}")
    
    assert response.status_code == 200
    assert len(response.json()["results"]) == len(batch["inputs"])
    print("✓ Batch prediction passed!")

def test_batch_too_large():
    """Test that batches > 32 are rejected."""
    print("\n--- Testing batch size limit ---")
    
    batch = {"inputs": ["test"] * 33}  # 33 inputs, should fail
    response = requests.post(f"{BASE_URL}/predict_batch", json=batch)
    print(f"Status: {response.status_code}")
    print(f"Body:   {json.dumps(response.json(), indent=2)}")
    assert response.status_code == 400
    print("✓ Batch size limit enforced!")

def test_empty_batch():
    """Test that empty batch is rejected."""
    print("\n--- Testing empty batch ---")
    
    batch = {"inputs": []}
    response = requests.post(f"{BASE_URL}/predict_batch", json=batch)
    print(f"Status: {response.status_code}")
    print(f"Body:   {json.dumps(response.json(), indent=2)}")
    assert response.status_code == 400
    print("✓ Empty batch rejected!")

if __name__ == "__main__":
    print("=== Model Server Tests ===")
    print("Make sure model server is running: uvicorn main:app --reload\n")
    
    test_health()
    test_single_predict()
    test_batch_predict()
    test_batch_too_large()
    test_empty_batch()
    
    print("\n=== All tests passed! ===")
