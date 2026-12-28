from fastapi import FastAPI, HTTPException
from pydantic import BaseModel
from model import load_model, predict_batch
import logging
import time

logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)

app = FastAPI(title="Inference Model Server")

# --- Request / Response Models ---

class PredictRequest(BaseModel):
    """Single prediction request."""
    input: str

class BatchPredictRequest(BaseModel):
    """Batch prediction request - this is what your Go worker will call."""
    inputs: list[str]

class PredictionResult(BaseModel):
    """Single prediction result."""
    label: str      # "POSITIVE" or "NEGATIVE"
    score: float    # Confidence 0-1

class BatchPredictResponse(BaseModel):
    """Batch prediction response."""
    results: list[PredictionResult]
    latency_ms: float   # How long inference took

class HealthResponse(BaseModel):
    """Health check response."""
    status: str
    model_loaded: bool

# --- Startup ---

@app.on_event("startup")
async def startup():
    """Load model when server starts."""
    load_model()

# --- Endpoints ---

@app.get("/health", response_model=HealthResponse)
async def health():
    """
    Health check endpoint.
    Your Go worker registry can poll this to check if model server is alive.
    """
    return {"status": "ok", "model_loaded": True}

@app.post("/predict")
async def predict(request: PredictRequest):
    """
    Single prediction endpoint.
    Useful for testing, but your Go worker should use /predict_batch.
    """
    try:
        results = predict_batch([request.input])
        return {"label": results[0]["label"], "score": results[0]["score"]}
    except Exception as e:
        logger.error(f"Prediction error: {e}")
        raise HTTPException(status_code=500, detail=str(e))

@app.post("/predict_batch")
async def predict_batch_endpoint(request: BatchPredictRequest):
    """
    Batch prediction endpoint - primary endpoint for Go workers.
    
    Accepts up to 32 inputs at once.
    This is what your Go worker will call after collecting a batch.
    """
    if len(request.inputs) == 0:
        raise HTTPException(status_code=400, detail="Inputs list is empty")
    
    if len(request.inputs) > 32:
        raise HTTPException(status_code=400, detail="Batch size exceeds maximum of 32")

    try:
        start_time = time.time()
        
        results = predict_batch(request.inputs)
        
        latency_ms = (time.time() - start_time) * 1000
        logger.info(f"Batch of {len(request.inputs)} completed in {latency_ms:.2f}ms")

        return {
            "results": [{"label": r["label"], "score": r["score"]} for r in results],
            "latency_ms": round(latency_ms, 2)
        }
    except Exception as e:
        logger.error(f"Batch prediction error: {e}")
        raise HTTPException(status_code=500, detail=str(e))