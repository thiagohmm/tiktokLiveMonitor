# Tiny question classifier (experimental)

Four labels: question, request, statement, noise. Train offline with Python 3 and numpy; inference is pure Go. This initial baseline uses hashed character n-grams and a linear softmax (16,388 parameters), not a CNN or generative LLM. No model is shipped until a representative labeled dataset is available.

Dataset JSONL: {"text":"vc aceita pix","label":"question"}.

Run: python ml/question/train.py dataset.jsonl weights.json

Use anonymized, authorized examples. Evaluate on separate live sessions and compare against existing regex before enabling. The deterministic split in the script is only a preliminary evaluation, not a session-independent benchmark. Do not use correlation labels as question labels automatically.

This stage does not change the production question buffer or Random Forest schema. Next stage: validate the exported model, integrate behind a feature flag, then version and retrain the forest with new probability features.
