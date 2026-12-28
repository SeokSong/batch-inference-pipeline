import json
import random
from datetime import datetime, timedelta

# Product categories
products = ["laptop", "phone", "headphones", "camera", "watch", "tablet", "speaker"]

# More templates
positive = [
    "Absolutely love this {product}! {detail} {rec}",
    "Best {product} I've ever owned. {detail} {rec}",
    "This {product} exceeded all my expectations! {detail}",
    "Amazing {product}! {detail} Would definitely buy again.",
    "Fantastic {product}. {detail} {rec}",
]

negative = [
    "Very disappointed with this {product}. {detail}",
    "Don't waste your money on this {product}. {detail}",
    "Terrible {product}. {detail} Returning it.",
    "This {product} is a joke. {detail}",
    "Worst {product} ever. {detail} Total regret.",
]

details = [
    "Great battery life.",
    "Build quality is excellent.",
    "Super fast performance.",
    "Screen is gorgeous.",
    "Sound quality is amazing.",
    "Very lightweight.",
    "Stopped working after 2 days.",
    "Battery drains in 2 hours.",
    "Cheap plastic feel.",
    "Screen is dim.",
    "Terrible sound quality.",
]

recommendations = [
    "Highly recommend!",
    "Five stars!",
    "Worth every penny!",
]

def generate_dataset(count=1000):
    reviews = []
    for _ in range(count):
        product = random.choice(products)
        
        if random.random() < 0.6:  # 60% positive
            template = random.choice(positive)
            detail = random.choice(details[:6])  # positive details
            rec = random.choice(recommendations) if random.random() < 0.5 else ""
        else:  # 40% negative
            template = random.choice(negative)
            detail = random.choice(details[6:])  # negative details
            rec = ""
        
        text = template.format(product=product, detail=detail, rec=rec).strip()
        reviews.append({"input": text})
    
    return reviews


def generate_dataset_with_duplicates(unique_count=1000, total_count=5000):
    """Generate dataset with duplicates to test caching"""
    unique_reviews = generate_dataset(unique_count)
    
    # Repeat reviews to create duplicates
    reviews = []
    while len(reviews) < total_count:
        reviews.extend(unique_reviews)
    
    # Shuffle and trim
    random.shuffle(reviews)
    return reviews[:total_count]

# Generate dataset with 80% duplicates
reviews = generate_dataset_with_duplicates(1000, 5000)
with open('data/test_inputs_5000_dupes.json', 'w') as f:
    json.dump(reviews, f, indent=2)
print("✓ Generated 5000 requests (1000 unique, 80% duplicates)")


# Generate different sizes
for size in [100, 500, 1000, 5000]:
    reviews = generate_dataset(size)
    filename = f'data/test_inputs_{size}.json'
    with open(filename, 'w') as f:
        json.dump(reviews, f, indent=2)
    print(f"✓ Generated {filename}")
    
    
    