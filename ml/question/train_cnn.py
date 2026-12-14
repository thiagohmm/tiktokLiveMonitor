#!/usr/bin/env python3
"""Char-CNN (TextCNN) para o classificador de perguntas — protótipo Fase 1b/2.

O modelo linear de char n-grams bateu um teto de precisão (~0.80): as
distribuições de P(question) de pergunta vs afirmação se sobrepoem (mediana
0.47 vs 0.32) e nenhum threshold atinge P≥0.95/R≥0.90. Este script protótipo
uma CNN em nível de caractere (embedding aprendido + convolução local +
max-pool global), que captura composição local ("nome+vai+voltar") que um bag
de n-grams não captura.

Treina no dataset sintético e avalia no(s) holdout(s) — mesmas métricas de
eval_holdout.py. Se bater as metas (question P≥0.95 / R≥0.90 / macro-F1≥0.90),
os pesos são exportados para JSON e portados para o Go
(backend/internal/questionclassifier).

Uso:
  .venv/bin/python train_cnn.py \
      --dataset datasets/synthetic-v3.jsonl \
      --holdout datasets/validation-candidates-v2.jsonl \
      --out model-cnn.json
"""
from __future__ import annotations

import argparse
import json
import random
import unicodedata

import numpy as np
import torch
import torch.nn as nn
import torch.nn.functional as F

LABELS = ["question", "request", "statement", "noise"]
PAD, UNK = 0, 1
MAX_LEN = 350
KERNELS = (3, 4, 5)


def fold(text: str) -> str:
    """Mesma normalização de eval_holdout.fold / questionclassifier: NFD sem
    marcas combinantes (acentos), minúsculas."""
    text = unicodedata.normalize("NFD", text)
    return "".join(c for c in text if unicodedata.category(c) != "Mn").lower()


def load_rows(path: str) -> list[tuple[str, int]]:
    rows = []
    with open(path, encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if not line:
                continue
            r = json.loads(line)
            rows.append((fold(r["text"]), LABELS.index(r["label"])))
    return rows


class CharTextCNN(nn.Module):
    """Embedding de caractere → conv1d (vários kernels) → ReLU → max-pool
    global (máscara de padding) → concat → dropout → linear."""

    def __init__(self, vocab_size: int, emb: int = 50, filters: int = 100,
                 kernels=KERNELS, num_classes: int = 4, drop: float = 0.5):
        super().__init__()
        self.emb = nn.Embedding(vocab_size, emb, padding_idx=PAD)
        self.convs = nn.ModuleList(
            [nn.Conv1d(emb, filters, k, padding=k // 2) for k in kernels])
        self.fc = nn.Linear(filters * len(kernels), num_classes)
        self.drop = drop

    def forward(self, x: torch.Tensor, mask: torch.Tensor) -> torch.Tensor:
        # x: (B, L) índices de caractere; mask: (B, L) bool (True = caractere real)
        e = self.emb(x).transpose(1, 2)              # (B, emb, L)
        L = mask.size(1)
        feats = []
        for conv in self.convs:
            c = F.relu(conv(e))                      # (B, F, L')
            c = c[:, :, :L]                          # alinha ao comprimento de entrada
            c = c.masked_fill(~mask.unsqueeze(1), -1e9)
            feats.append(c.max(dim=2).values)        # max global → (B, F)
        h = torch.cat(feats, dim=1)
        h = F.dropout(h, self.drop, self.training)
        return self.fc(h)


def encode(msgs: list[str], vocab: dict[str, int]):
    b = len(msgs)
    ml = max(1, min(max((len(m) for m in msgs), default=1), MAX_LEN))
    x = np.full((b, ml), PAD, dtype=np.int64)
    mask = np.zeros((b, ml), dtype=bool)
    for i, m in enumerate(msgs):
        m = m[:MAX_LEN]
        for j, ch in enumerate(m):
            x[i, j] = vocab.get(ch, UNK)
            mask[i, j] = True
    return torch.from_numpy(x), torch.from_numpy(mask)


def build_vocab(rows: list[tuple[str, int]], min_freq: int = 2) -> dict[str, int]:
    freq: dict[str, int] = {}
    for text, _ in rows:
        for ch in text:
            freq[ch] = freq.get(ch, 0) + 1
    # 0=PAD, 1=UNK; caracteres frequentes a partir de 2 (filtra antes de enumerar).
    chars = [ch for ch, f in sorted(freq.items()) if f >= min_freq]
    return {ch: i + 2 for i, ch in enumerate(chars)}


@torch.no_grad()
def predict_probs(model: nn.Module, msgs: list[str], vocab: dict[str, int],
                  batch: int = 256) -> np.ndarray:
    model.eval()
    out = []
    for i in range(0, len(msgs), batch):
        x, mask = encode(msgs[i:i + batch], vocab)
        out.append(torch.softmax(model(x, mask), dim=1).numpy())
    return np.concatenate(out)


def metrics(y_true: np.ndarray, probs: np.ndarray) -> dict:
    y_pred = probs.argmax(axis=1)
    res = {"accuracy": float((y_pred == y_true).mean()), "per": {}}
    f1s = []
    for ci, lab in enumerate(LABELS):
        tp = int(((y_pred == ci) & (y_true == ci)).sum())
        fp = int(((y_pred == ci) & (y_true != ci)).sum())
        fn = int(((y_pred != ci) & (y_true == ci)).sum())
        p = tp / (tp + fp) if tp + fp else 0.0
        r = tp / (tp + fn) if tp + fn else 0.0
        f1 = 2 * p * r / (p + r) if p + r else 0.0
        f1s.append(f1)
        res["per"][lab] = {"precision": p, "recall": r, "f1": f1,
                           "support": int((y_true == ci).sum()),
                           "predicted": int((y_pred == ci).sum())}
    res["macro_f1"] = float(np.mean(f1s))
    return res


def make_batch(batch_rows, vocab):
    texts = [t for t, _ in batch_rows]
    ys = [y for _, y in batch_rows]
    x, mask = encode(texts, vocab)
    return x, mask, torch.tensor(ys)


def main() -> int:
    ap = argparse.ArgumentParser(description="char-CNN do classificador de perguntas")
    ap.add_argument("--dataset", default="datasets/synthetic-v3.jsonl")
    ap.add_argument("--holdout", action="append", default=None)
    ap.add_argument("--out", default="model-cnn.json")
    ap.add_argument("--dump-preds", default=None,
                    help="escreve predições por holdout em JSONL (texto, verdade, pred, probs)")
    ap.add_argument("--epochs", type=int, default=40)
    ap.add_argument("--batch", type=int, default=64)
    ap.add_argument("--lr", type=float, default=1e-3)
    ap.add_argument("--emb", type=int, default=50)
    ap.add_argument("--filters", type=int, default=100)
    ap.add_argument("--noise-oversample", type=int, default=2740,
                    help="alvo de linhas noise no treino (oversampling com reposição)")
    ap.add_argument("--seed", type=int, default=42)
    a = ap.parse_args()

    holdouts = a.holdout or ["datasets/validation-candidates-v2.jsonl"]
    torch.manual_seed(a.seed)
    random.seed(a.seed)
    np.random.seed(a.seed)

    rows = load_rows(a.dataset)
    lens = [len(t) for t, _ in rows]
    vocab = build_vocab(rows)
    print(f"dataset: {len(rows)} linhas | vocab: {len(vocab)} chars (+PAD/UNK)")
    print(f"comprimento: mediana {int(np.median(lens))} p90 {int(np.percentile(lens, 90))} "
          f"max {max(lens)} (MAX_LEN={MAX_LEN})")

    # Split interno determinístico (early stopping) — 85/15.
    idx = list(range(len(rows)))
    random.shuffle(idx)
    cut = int(len(rows) * 0.85)
    tr = [rows[i] for i in idx[:cut]]
    va = [rows[i] for i in idx[cut:]]

    # Oversampling de noise no TREINO apenas (classe minoritária da convenção).
    noise_rows = [r for r in tr if r[1] == 3]
    extra = max(0, a.noise_oversample - len(noise_rows))
    tr_train = tr + [random.choice(noise_rows) for _ in range(extra)]

    # Data augmentation no TREINO apenas para eliminar vieses espúrios:
    # 1) Em synthetic-v3, "@" aparece em ~12% de question/request e 0% de statement,
    #    fazendo a CNN decorar "@" -> question. Prefixamos @handles sintéticos em
    #    ~15% das statements e ~10% de noise.
    # 2) Prefixamos saudações ("boa noite ", "oi ") em ~8% das questions para que
    #    "boa noite como funciona" não seja puxado para statement.
    fake_handles = ("@user ", "@amg ", "@maria ", "@ana ", "@joao ", "@@ ", "@s.h ", "@juju ")
    greetings = ("boa noite ", "oi ", "oii ", "ola ", "amiga ")
    aug_rows = []
    for text, lab in tr_train:
        if lab == 2 and "@" not in text and random.random() < 0.15:
            aug_rows.append((random.choice(fake_handles) + text, lab))
        elif lab == 3 and "@" not in text and random.random() < 0.08:
            aug_rows.append((random.choice(fake_handles) + text, lab))
        elif lab == 0 and random.random() < 0.08:
            aug_rows.append((random.choice(greetings) + text, lab))
    tr_train.extend(aug_rows)
    random.shuffle(tr_train)
    print(f"treino: {len(tr_train)} linhas (noise oversampled p/ {a.noise_oversample}, "
          f"aug={len(aug_rows)}) | val: {len(va)}")

    model = CharTextCNN(len(vocab) + 2, emb=a.emb, filters=a.filters)
    opt = torch.optim.Adam(model.parameters(), lr=a.lr, weight_decay=1e-4)
    lossf = nn.CrossEntropyLoss(label_smoothing=0.05)

    best_val, best_state, patience = float("inf"), None, 5
    for ep in range(1, a.epochs + 1):
        random.shuffle(tr_train)
        model.train()
        tot = n = 0
        for i in range(0, len(tr_train), a.batch):
            x, mask, y = make_batch(tr_train[i:i + a.batch], vocab)
            opt.zero_grad()
            loss = lossf(model(x, mask), y)
            loss.backward()
            opt.step()
            tot += float(loss.detach()) * len(y)
            n += len(y)
        model.eval()
        vl = vn = 0
        preds, labels = [], []
        with torch.no_grad():
            for i in range(0, len(va), 256):
                x, mask, y = make_batch(va[i:i + 256], vocab)
                logits = model(x, mask)
                vl += float(lossf(logits, y)) * len(y)
                vn += len(y)
                preds.append(logits.argmax(1).numpy())
                labels.append(y.numpy())
        val_loss = vl / vn
        vp = np.concatenate(preds)
        vy = np.concatenate(labels)
        val_acc = float((vp == vy).mean())
        print(f"epoch {ep:2d}  train_loss {tot / n:.3f}  val_loss {val_loss:.3f}  "
              f"val_acc {val_acc:.3f}")
        if val_loss < best_val - 1e-4:
            best_val = val_loss
            best_state = {k: v.clone() for k, v in model.state_dict().items()}
            patience = 6
        else:
            patience -= 1
            if patience == 0:
                print(f"early stop no epoch {ep}")
                break
    if best_state is not None:
        model.load_state_dict(best_state)

    # Avalia no(s) holdout(s) reais.
    for hpath in holdouts:
        hrows = load_rows(hpath)
        texts = [t for t, _ in hrows]
        y = np.array([l for _, l in hrows])
        probs = predict_probs(model, texts, vocab)
        m = metrics(y, probs)
        if a.dump_preds:
            tag = hpath.rsplit("/", 1)[-1].replace(".jsonl", "")
            dp = (a.dump_preds.replace(".jsonl", f"-{tag}.jsonl")
                  if ".jsonl" in a.dump_preds else a.dump_preds + f"-{tag}.jsonl")
            with open(dp, "w", encoding="utf-8") as fh:
                for i in range(len(texts)):
                    rec = {"text": texts[i], "true": LABELS[int(y[i])],
                           "pred": LABELS[int(probs[i].argmax())],
                           "probs": {l: round(float(probs[i][ci]), 3)
                                     for ci, l in enumerate(LABELS)}}
                    fh.write(json.dumps(rec, ensure_ascii=False) + "\n")
            print(f"predições → {dp}")
        print(f"\n=== CNN vs {hpath} ({len(hrows)} linhas) ===")
        print(f"accuracy: {m['accuracy']:.3f}   macro-F1: {m['macro_f1']:.3f}")
        print(f"{'classe':10s} {'prec':>6s} {'recall':>7s} {'f1':>6s} {'sup':>4s} {'pred':>5s}")
        for lab in LABELS:
            d = m["per"][lab]
            print(f"{lab:10s} {d['precision']:6.3f} {d['recall']:7.3f} "
                  f"{d['f1']:6.3f} {d['support']:4d} {d['predicted']:5d}")
        q = m["per"]["question"]
        print(f"metas: question P≥0.95 {'✓' if q['precision'] >= 0.95 else '✗'} "
              f"({q['precision']:.3f})  R≥0.90 {'✓' if q['recall'] >= 0.90 else '✗'} "
              f"({q['recall']:.3f})  macro-F1≥0.90 "
              f"{'✓' if m['macro_f1'] >= 0.90 else '✗'} ({m['macro_f1']:.3f})")

    # Exporta pesos + vocab para JSON (port Go).
    sd = model.state_dict()
    export = {
        "version": 2,
        "model": "charcnn",
        "labels": LABELS,
        "emb": a.emb,
        "filters": a.filters,
        "kernels": list(KERNELS),
        "max_len": MAX_LEN,
        "vocab": vocab,
        "emb_w": sd["emb.weight"].tolist(),
        "convs_w": [sd[f"convs.{i}.weight"].tolist() for i in range(len(KERNELS))],
        "convs_b": [sd[f"convs.{i}.bias"].tolist() for i in range(len(KERNELS))],
        "fc_w": sd["fc.weight"].tolist(),
        "fc_b": sd["fc.bias"].tolist(),
    }
    with open(a.out, "w", encoding="utf-8") as fh:
        json.dump(export, fh)
    print(f"\npesos exportados → {a.out}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())