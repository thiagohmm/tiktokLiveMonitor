"""Train a tiny character n-gram softmax classifier; export portable JSON."""
import argparse
import json
import hashlib
import numpy as np

LABELS = ["question", "request", "statement", "noise"]
DIM = 4096

def features(text):
    text = "^" + text.strip().lower() + "$"
    ids = []
    for n in (2, 3, 4):
        for i in range(len(text)-n+1):
            h = 2166136261
            for b in text[i:i+n].encode("utf-8"):
                h = ((h ^ b) * 16777619) & 0xffffffff
            ids.append(h % DIM)
    return np.bincount(ids, minlength=DIM).astype(np.float32) / max(1, len(ids))

def main():
    p = argparse.ArgumentParser()
    p.add_argument("dataset")
    p.add_argument("output")
    p.add_argument("--epochs", type=int, default=80)
    p.add_argument("--noise-oversample", type=int, default=1,
                   help="repete linhas noise no treino (classe minoritária: "
                        "o pool da convenção tem ~140 strings únicas)")
    a = p.parse_args()
    rows = {}
    with open(a.dataset, encoding="utf-8") as f:
        for line in f:
            r = json.loads(line)
            t = r["text"].strip().lower()
            if t in rows and rows[t] != r["label"]:
                raise ValueError("conflicting labels: " + t)
            rows[t] = r["label"]
    train, test = [], []
    for t, label in rows.items():
        bucket = int(hashlib.sha256(t.encode()).hexdigest(), 16) % 5
        (test if bucket == 0 else train).append((t, label))
    if not train or not test or set(l for _, l in train) != set(LABELS):
        raise ValueError("need all four labels in training and a held-out split")
    def arrays(data):
        return np.stack([features(t) for t, _ in data]), np.array([LABELS.index(l) for _, l in data])
    if a.noise_oversample > 1:
        train = train + [t for t in train if t[1] == "noise"] * (a.noise_oversample - 1)
    x, y = arrays(train)
    w = np.zeros((DIM, 4), np.float32)
    b = np.zeros(4, np.float32)
    rng = np.random.default_rng(42)
    for _ in range(a.epochs):
        order = rng.permutation(len(x))
        for start in range(0, len(x), 64):
            idx = order[start:start+64]
            z = x[idx] @ w + b
            e = np.exp(z-z.max(axis=1, keepdims=True))
            e /= e.sum(axis=1, keepdims=True)
            e[np.arange(len(idx)), y[idx]] -= 1
            w -= 0.5 * (x[idx].T @ e / len(idx) + 0.00001*w)
            b -= 0.5 * e.mean(axis=0)
    tx, ty = arrays(test)
    pred = (tx @ w + b).argmax(axis=1)
    print("held-out accuracy:", float((pred == ty).mean()))
    for i, label in enumerate(LABELS):
        tp = int(((pred == i) & (ty == i)).sum())
        print(label, "precision", tp/max(1,int((pred == i).sum())), "recall", tp/max(1,int((ty == i).sum())))
    with open(a.output, "w", encoding="utf-8") as f:
        json.dump(dict(version=1, weights=w.tolist(), bias=b.tolist()), f, allow_nan=False)

if __name__ == "__main__":
    main()
