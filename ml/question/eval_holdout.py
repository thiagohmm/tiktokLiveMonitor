#!/usr/bin/env python3
"""Avalia model.json no holdout session-independent (validation-candidates.jsonl).

Métricas: accuracy, precision/recall/F1 por classe, macro-F1 e matriz de
confusão. Compara também com o baseline regex (espelho de looksLikeQuestion
em backend/internal/monitor/helpers.go) para o par question/gate.

Uso:
  python3 ml/question/eval_holdout.py [model.json] [validation-candidates.jsonl]
"""
from __future__ import annotations

import json
import sys
import unicodedata

import numpy as np

LABELS = ["question", "request", "statement", "noise"]
DIM = 4096


def features(text: str) -> np.ndarray:
    """Espelho de questionclassifier.features / train.py (char n-grams 2..4)."""
    text = "^" + text.strip().lower() + "$"
    ids = []
    for n in (2, 3, 4):
        for i in range(len(text) - n + 1):
            h = 2166136261
            for b in text[i:i + n].encode("utf-8"):
                h = ((h ^ b) * 16777619) & 0xFFFFFFFF
            ids.append(h % DIM)
    return np.bincount(ids, minlength=DIM).astype(np.float32) / max(1, len(ids))


def fold(text: str) -> str:
    text = unicodedata.normalize("NFD", text)
    return "".join(c for c in text if unicodedata.category(c) != "Mn").lower()


# Espelho de looksLikeQuestion (QUESTION_CUES em monitor/helpers.go).
QUESTION_CUES = [
    "pq ", " pk ", " por que", " porque", " como", " quando", " onde", " aonde",
    " quem", " qual", " quais", " quanto", " quantos", " quantas", " sera", " duvida",
    "me diz", "me fala", "alguem sabe", "algm sabe", "tem como", "da pra", "significa",
]


def regex_gate(text: str) -> bool:
    t = text.strip().lower()
    if "?" in text or "¿" in text:
        return True
    f = fold(t)
    return any(c in f for c in QUESTION_CUES)


def metrics(y_true: list[int], y_pred: list[int]) -> dict:
    out = {"accuracy": float(np.mean(np.array(y_true) == np.array(y_pred)))}
    f1s = []
    for i, label in enumerate(LABELS):
        tp = sum(1 for t, p in zip(y_true, y_pred) if t == i and p == i)
        fp = sum(1 for t, p in zip(y_true, y_pred) if t != i and p == i)
        fn = sum(1 for t, p in zip(y_true, y_pred) if t == i and p != i)
        prec = tp / (tp + fp) if tp + fp else 0.0
        rec = tp / (tp + fn) if tp + fn else 0.0
        f1 = 2 * prec * rec / (prec + rec) if prec + rec else 0.0
        out[label] = {"precision": prec, "recall": rec, "f1": f1,
                      "support": tp + fn, "predicted": tp + fp}
        f1s.append(f1)
    out["macro_f1"] = float(np.mean(f1s))
    return out


def main() -> int:
    model_path = sys.argv[1] if len(sys.argv) > 1 else "model.json"
    holdout_path = sys.argv[2] if len(sys.argv) > 2 else "datasets/validation-candidates.jsonl"

    with open(model_path, encoding="utf-8") as fh:
        model = json.load(fh)
    w = np.array(model["weights"], dtype=np.float32)
    b = np.array(model["bias"], dtype=np.float32)

    rows = []
    with open(holdout_path, encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if line:
                rows.append(json.loads(line))

    texts = [r["text"] for r in rows]
    y_true = [LABELS.index(r["label"]) for r in rows]
    X = np.stack([features(t) for t in texts])
    Z = X @ w + b
    y_pred = Z.argmax(axis=1).tolist()

    m = metrics(y_true, y_pred)
    print(f"modelo: {model_path}  |  holdout: {holdout_path} ({len(rows)} linhas)")
    print(f"accuracy: {m['accuracy']:.3f}   macro-F1: {m['macro_f1']:.3f}")
    print(f"{'classe':10s} {'prec':>6s} {'recall':>7s} {'f1':>6s} {'sup':>4s} {'pred':>5s}")
    for label in LABELS:
        d = m[label]
        print(f"{label:10s} {d['precision']:6.3f} {d['recall']:7.3f} {d['f1']:6.3f} "
              f"{d['support']:4d} {d['predicted']:5d}")

    # Matriz de confusão (linhas=verdade, colunas=predito)
    print("\nmatriz de confusão (linhas=verdade, colunas=predito):")
    print(" " * 10 + "  ".join(f"{l[:4]:>4s}" for l in LABELS))
    for i, label in enumerate(LABELS):
        cells = []
        for j in range(len(LABELS)):
            cells.append(sum(1 for t, p in zip(y_true, y_pred) if t == i and p == j))
        print(f"{label[:4]:>4s}   " + "  ".join(f"{c:4d}" for c in cells))

    # Baseline regex no par question/gate
    gate_true = [1 if t == 0 else 0 for t in y_true]
    gate_pred = [1 if regex_gate(r["text"]) else 0 for r in rows]
    tp = sum(1 for t, p in zip(gate_true, gate_pred) if t == 1 and p == 1)
    fp = sum(1 for t, p in zip(gate_true, gate_pred) if t == 0 and p == 1)
    fn = sum(1 for t, p in zip(gate_true, gate_pred) if t == 1 and p == 0)
    prec = tp / (tp + fp) if tp + fp else 0.0
    rec = tp / (tp + fn) if tp + fn else 0.0
    print(f"\nbaseline regex looksLikeQuestion (question vs resto): "
          f"precision {prec:.3f}  recall {rec:.3f}")

    # Metas do plano
    q = m["question"]
    print(f"\nmetas: question P≥0.95 {'✓' if q['precision'] >= 0.95 else '✗'} "
          f"({q['precision']:.3f})  R≥0.90 {'✓' if q['recall'] >= 0.90 else '✗'} "
          f"({q['recall']:.3f})  macro-F1≥0.90 {'✓' if m['macro_f1'] >= 0.90 else '✗'} "
          f"({m['macro_f1']:.3f})")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())