from transformers import pipeline
import logging

logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)

_classifier = None

def load_model():
    global _classifier
    logger.info("Loading sentiment analysis model ...")
    _classifier = pipeline(
        "sentiment-analysis",
        model="distilbert-base-uncased-finetuned-sst-2-english"
    )
    logger.info("Model Loaded sucessfully")
    
def get_classsifer():
    if _classifier is None:
        raise RuntimeError("Model not loaded, Call load_model() first.")
    return _classifier  

def predict_batch(inputs: list[str]) -> list[dict]:
    """
    Run sentiment analysis on a batch of inputs.
    
    Args:
        inputs: List of text strings to classify
        
    Returns:
        List of dicts, each containing:
            - label: "POSITIVE" or "NEGATIVE"
            - score: confidence score (0-1)
    
    Example:
        inputs = ["I love this!", "This is terrible"]
        results = predict_batch(inputs)
        # [{"label": "POSITIVE", "score": 0.99}, {"label": "NEGATIVE", "score": 0.98}]
    """
    classifer = get_classsifer()
    
    logger.info(f"Running inference on batch of {len(inputs)} inputs")
    
    # Without batch_size the pipeline runs the model on one input at a time.
    results = classifer(inputs, batch_size=len(inputs))
    
    logger.info(f"Batch inference complete. Results: {results}")
    return results