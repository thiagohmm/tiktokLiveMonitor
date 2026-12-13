#!/usr/bin/env python3
"""Exporta e anonimiza dados reais para o dataset do classificador de perguntas.

Fase 1 do plano (plans/pinned-correlation-training.md):
  - user_messages: mensagens reais de chat (removes uniqueId/username/live_name;
    o texto já vem em minúsculas do AddUserMessageDedup);
  - pinned_comments que parecem pergunta: validação humana → label "question"
    (mesmo filtro do runtime: looksLikeQuestion em monitor/helpers.go).

Os exports brutos ficam em ml/question/datasets/ e são gitignored (contêm texto
de chat real). O dataset final anonimizado (pinned-v1.jsonl) é versionado.

Uso (via túnel SSH para o Postgres de produção):
  DATABASE_URL=postgres://... python3 ml/question/build_pinned_dataset.py export
"""
from __future__ import annotations

import argparse
import json
import os
import random
import re
import sys
import unicodedata

try:
    import psycopg
except ImportError:
    sys.exit("psycopg é necessário: pip install 'psycopg[binary]'")

# Espelho de looksLikeQuestion (backend/internal/monitor/helpers.go).
QUESTION_CUES = [
    "pq ", " pk ", " por que", " porque", " como", " quando", " onde", " aonde",
    " quem", " qual", " quais", " quanto", " quantos", " quantas", " sera", " duvida",
    "me diz", "me fala", "alguem sabe", "algm sabe", "tem como", "da pra", "significa",
]

DATASET_DIR = os.path.join(os.path.dirname(os.path.abspath(__file__)), "datasets")

# Scrub leve de identificadores diretos no texto livre (datas, telefones,
# e-mails). Nomes em texto livre são inerentes ao sinal de treino (o plano
# define anonimização como remoção das colunas uniqueId/nickname).
RE_EMAIL = re.compile(r"\b[\w.+-]+@[\w-]+\.[\w.]+\b")
RE_PHONE = re.compile(r"\b(?:\+?55\s?)?(?:\(?\d{2}\)?\s?)?\d{4,5}-?\d{4}\b")
RE_DATE = re.compile(r"\b\d{1,2}/\d{1,2}/\d{2,4}\b")


def scrub(text: str) -> str:
    text = RE_EMAIL.sub("[email]", text)
    text = RE_PHONE.sub("[fone]", text)
    text = RE_DATE.sub("[data]", text)
    return text


def fold(text: str) -> str:
    """Lowercase + remove acentos (equivalente ao foldKey do Go)."""
    text = unicodedata.normalize("NFD", text)
    text = "".join(c for c in text if unicodedata.category(c) != "Mn")
    return text.lower().strip()


def looks_like_question(comment: str) -> bool:
    raw = comment.strip()
    if not raw:
        return False
    if any(c in raw for c in "?¿"):
        return True
    f = " " + fold(raw)
    return any(cue in f for cue in QUESTION_CUES)


def export(db_url: str, out_dir: str) -> int:
    os.makedirs(out_dir, exist_ok=True)
    msgs_path = os.path.join(out_dir, "raw_messages.jsonl")
    pins_path = os.path.join(out_dir, "raw_pins.jsonl")

    with psycopg.connect(db_url) as conn, conn.cursor() as cur:
        # --- mensagens reais de chat (pool sem rótulo) ---
        cur.execute(
            "SELECT message, live_id FROM user_messages "
            "WHERE btrim(message) <> '' ORDER BY id"
        )
        seen: set[str] = set()
        n_msgs = 0
        with open(msgs_path, "w", encoding="utf-8") as fh:
            for message, live_id in cur:
                text = message.strip()
                if text in seen:
                    continue
                seen.add(text)
                fh.write(json.dumps({"text": text, "live_id": live_id},
                                    ensure_ascii=False) + "\n")
                n_msgs += 1

        # --- pins que parecem pergunta (rótulo humano: question) ---
        cur.execute(
            "SELECT comment, live_id, is_follower FROM pinned_comments "
            "WHERE btrim(comment) <> '' ORDER BY id"
        )
        seen_pins: set[str] = set()
        n_pins_total = n_pins_q = 0
        with open(pins_path, "w", encoding="utf-8") as fh:
            for comment, live_id, is_follower in cur:
                n_pins_total += 1
                if not looks_like_question(comment):
                    continue
                text = comment.strip()
                key = fold(text)
                if key in seen_pins:
                    continue
                seen_pins.add(key)
                fh.write(json.dumps(
                    {"text": text, "live_id": live_id,
                     "is_follower": is_follower, "label": "question"},
                    ensure_ascii=False) + "\n")
                n_pins_q += 1

    print(f"mensagens reais únicas : {n_msgs}")
    print(f"pins totais            : {n_pins_total}")
    print(f"pins-pergunta únicos   : {n_pins_q}")
    print(f"saída: {msgs_path}")
    print(f"       {pins_path}")
    return 0


def sample_validation(db_url: str, out_dir: str, target: int, per_life: int,
                      seed: int) -> int:
    """Gera subconjunto de validação manual: lives inteiras.

    Session-independent: lives inteiras no teste, nunca buckets de hash.
    Vidas com pins podem ser escolhidas — a montagem do dataset final exclui
    as perturbações de pins dessas vidas (campo pin_live_id no sintético),
    então não há vazamento de rótulos via pins. Mensagens reais sem rótulo
    não entraram no treino: o holdout é 100% não visto.
    """
    rng = random.Random(seed)

    by_life: dict[str, list[str]] = {}
    with psycopg.connect(db_url) as conn, conn.cursor() as cur:
        cur.execute(
            "SELECT message, live_id FROM user_messages "
            "WHERE btrim(message) <> '' AND live_id IS NOT NULL ORDER BY id"
        )
        for message, live_id in cur:
            by_life.setdefault(str(live_id), []).append(message.strip())

    eligible = [(lid, msgs) for lid, msgs in by_life.items()
                if len(msgs) >= 40]
    # Vidas com mais mensagens primeiro (melhor cobertura de contexto)
    eligible.sort(key=lambda t: -len(t[1]))

    picked: list[tuple[str, str]] = []
    for lid, msgs in eligible:
        if len(picked) >= target:
            break
        take = msgs if len(msgs) <= per_life else rng.sample(msgs, per_life)
        for text in take:
            picked.append((lid, scrub(text)))

    path = os.path.join(out_dir, "validation-candidates.jsonl")
    with open(path, "w", encoding="utf-8") as fh:
        for lid, text in picked:
            fh.write(json.dumps({"text": text, "live_id": lid,
                                 "label": ""}, ensure_ascii=False) + "\n")

    lives = len({lid for lid, _ in picked})
    print(f"vidas elegíveis (≥40 msgs): {len(eligible)}")
    print(f"vidas selecionadas: {lives} | candidatos: {len(picked)}")
    print(f"saída: {path} (preencha o campo label: question|request|statement|noise)")
    print("nota: a montagem final exclui as perturbações de pins dessas vidas")
    print("      (campo pin_live_id) para manter o holdout session-independent")
    return 0


def main() -> int:
    ap = argparse.ArgumentParser(description="dataset do classificador de perguntas")
    ap.add_argument("command", choices=["export", "sample-validation"],
                    help="exporta os dados reais | gera subconjunto de validação")
    ap.add_argument("--out", default=DATASET_DIR, help="diretório de saída")
    ap.add_argument("--target", type=int, default=400,
                    help="total de candidatos de validação (default 400)")
    ap.add_argument("--per-life", type=int, default=100,
                    help="máximo de mensagens por vida (default 100)")
    ap.add_argument("--seed", type=int, default=7)
    args = ap.parse_args()

    db_url = os.environ.get("DATABASE_URL")
    if not db_url:
        sys.exit("DATABASE_URL é obrigatório (túnel SSH para o Postgres de produção)")

    if args.command == "export":
        return export(db_url, args.out)
    if args.command == "sample-validation":
        return sample_validation(db_url, args.out, args.target,
                                 args.per_life, args.seed)
    return 1


if __name__ == "__main__":
    raise SystemExit(main())