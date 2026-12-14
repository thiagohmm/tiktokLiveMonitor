#!/usr/bin/env python3
"""Monta dataset híbrido (sintético + mensagens reais de lives FORA do holdout).

Garantia de isolamento session-independente:
- Nenhum live_id presente no holdout entra no treino (nem de raw_messages, nem de
  raw_pins, nem de pin_live_id do sintético).
- Nenhum texto idêntico após fold(text) ao holdout entra no treino.
"""
from __future__ import annotations

import argparse
import json
import random
import re
import unicodedata
from collections import Counter


def fold(text: str) -> str:
    text = unicodedata.normalize("NFD", text)
    return "".join(c for c in text if unicodedata.category(c) != "Mn").lower().strip()


RE_QUESTION_CUES = re.compile(
    r"(\?|¿|\b(pq|pk|por\s+que|porque|como|quando|onde|aonde|quem|qual|quais|"
    r"quanto|quantos|quantas|sera|duvida|significa|vai\s+voltar|volta\s+com|"
    r"me\s+procura|vai\s+me\s+procurar|sente\s+falta|sente\s+algo|tem\s+sentimento|"
    r"conselho|vida\s+amorosa|vida\s+financeira|area\s+espiritual|tem\s+como|"
    r"da\s+pra|alguem\s+sabe|algm\s+sabe|posso\s+mandar|pode\s+mandar|"
    r"quero\s+fazer\s+uma\s+pergunta|posso\s+fazer\s+uma\s+pergunta|tiragem|tira\s+no\s+gratuito)\b)",
    re.IGNORECASE,
)

RE_REQUEST = re.compile(
    r"^\s*(@\S+\s+)?(me\s+responde|mim\s+responde|responde(\s+eu|\s+ai|\s+no|\s+pf|\s+por\s+favor)?|"
    r"responda|olha\s+o\s+verdinho|chama\s+ela|chama\s+no|manda\s+salve|poe\s+|"
    r"fala\s+mais\s+sobre|tenta\s+colocar|le\s+meu|leia\s+meu|fixa\s+meu)\b",
    re.IGNORECASE,
)

RE_NOISE = re.compile(
    r"^(\s*[?!.,…❤️🩷🔥👏🙌✨💫🙏😂🤣😭😍🥰😘🤡🌸]+|\s*(k+|rs+|ha+|he+|kk+|ah+|oi+|ola+|up|top|amem|sim|nao|ss|nn|ok|uhum|epa|eita)\s*[!.]*)$",
    re.IGNORECASE,
)

# Heurística conservadora de nome próprio + pergunta implícita (evita contaminar statements).
RE_LIKELY_PERSON_QUERY = re.compile(
    r"(\[data\]|\b\d{1,2}/\d{1,2}\b|\b(energia|futuro|casamento|namoro|ex\b|marido|esposa|filho|filha|"
    r"cadeia|liberdade|gravidez|trabalho\s+espiritual|sentimento|intencoes|afastamento|procurar|"
    r"voltar|juntos|reconciliacao|conselho|financeir\w*|amoros\w*|espiritual|cartas|tarot|baralho|tiragem|sente)\b)",
    re.IGNORECASE,
)

# Sinais POSITIVOS de afirmação conversacional real de chat de live (alta precisão).
RE_POSITIVE_STATEMENT = re.compile(
    r"\b(obrigad[ao]|gratidao|linda|maravilhosa|arrasou|verdade|concordo|parabens|amei|"
    r"amo\s+(voce|vc|suas|essa|a\s+live)|gatinha|perfeita|diva|fofa|que\s+bom|ta\s+bom|"
    r"tabom|entao\s+ta|tudo\s+bem|deus\s+abencoe|cheguei|entrei\s+agora|ja\s+segui|"
    r"ja\s+curti|mandei\s+a\s+meta|mandei\s+presente|mandei\s+rosa|mandei\s+perfume|"
    r"mandei\s+buque|mandei\s+bola|paguei|fura\s+fila|subiu|nao\s+apareceu|copia\s+e\s+cola|"
    r"nem\s+sabia|nossa|eita|kkk|haha|rsrs|akaka|pior\s+que|imagina|meu\s+maior\s+medo|"
    r"nao\s+atende|so\s+particular|passou\s+de|vou\s+entrar\s+em\s+contato|ja\s+quero|"
    r"ja\s+era\s+fa|com\s+certeza|exatamente|acertou|bateu\s+tudo|meu\s+deus|misericordia|"
    r"tadinha|coitada|sorry|boanoite|boa\s+noite|bom\s+dia|boa\s+tarde|adorei|top\s+demais|"
    r"incrivel|sensacional|show|demais|verdadeiro|arrasando|sucesso|bencao|amem\s+jesus)\b",
    re.IGNORECASE,
)


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--synthetic", default="datasets/synthetic-v3.jsonl")
    ap.add_argument("--raw-messages", default="datasets/raw_messages.jsonl")
    ap.add_argument("--raw-pins", default="datasets/raw_pins.jsonl")
    ap.add_argument("--holdout", default="datasets/validation-candidates-v4.jsonl")
    ap.add_argument("--out", default="datasets/train-mixed-v5.jsonl")
    ap.add_argument("--max-real-statement", type=int, default=1800)
    ap.add_argument("--max-real-question-chat", type=int, default=400)
    ap.add_argument("--max-real-noise", type=int, default=350)
    ap.add_argument("--max-real-request", type=int, default=200)
    ap.add_argument("--seed", type=int, default=42)
    a = ap.parse_args()

    rng = random.Random(a.seed)

    holdout_rows = [json.loads(l) for l in open(a.holdout, encoding="utf-8") if l.strip()]
    holdout_lives = {str(r.get("live_id") or "") for r in holdout_rows if r.get("live_id")}
    holdout_texts = {fold(r["text"]) for r in holdout_rows}

    out_rows: list[dict] = []
    seen_texts: set[str] = set()

    # 1. Sintético (filtrando qualquer linha com pin_live_id no holdout ou texto igual ao holdout)
    synth_kept = 0
    for line in open(a.synthetic, encoding="utf-8"):
        line = line.strip()
        if not line:
            continue
        r = json.loads(line)
        if str(r.get("pin_live_id") or "") in holdout_lives:
            continue
        ft = fold(r["text"])
        if not ft or ft in holdout_texts:
            continue
        out_rows.append({"text": r["text"], "label": r["label"], "src": "synth"})
        seen_texts.add(ft)
        synth_kept += 1

    # 2. Pins reais (question) de lives fora do holdout
    real_q: list[str] = []
    for line in open(a.raw_pins, encoding="utf-8"):
        line = line.strip()
        if not line:
            continue
        r = json.loads(line)
        if str(r.get("live_id") or "") in holdout_lives:
            continue
        ft = fold(r["text"])
        if not ft or ft in holdout_texts or ft in seen_texts or len(ft) < 5:
            continue
        real_q.append(r["text"])
        seen_texts.add(ft)

    # 3. Mensagens reais de lives fora do holdout (classificação conservadora de alta precisão)
    real_stmt: list[str] = []
    real_noise: list[str] = []
    real_req: list[str] = []
    real_q_chat: list[str] = []

    raw_msgs = [json.loads(l) for l in open(a.raw_messages, encoding="utf-8") if l.strip()]
    rng.shuffle(raw_msgs)

    for r in raw_msgs:
        if str(r.get("live_id") or "") in holdout_lives:
            continue
        text = (r.get("text") or "").strip()
        ft = fold(text)
        if not ft or ft in holdout_texts or ft in seen_texts:
            continue

        if RE_NOISE.match(ft) or len(re.sub(r"[^a-z0-9]", "", ft)) <= 1:
            if len(real_noise) < a.max_real_noise:
                real_noise.append(text)
                seen_texts.add(ft)
            continue

        if RE_REQUEST.search(ft) and "?" not in text:
            if len(real_req) < a.max_real_request:
                real_req.append(text)
                seen_texts.add(ft)
            continue

        if "?" in text and len(ft) >= 10:
            if len(real_q_chat) < a.max_real_question_chat:
                real_q_chat.append(text)
                seen_texts.add(ft)
            continue

        # Statement real de alta precisão: exige marcador conversacional positivo
        # e ausência total de sinais de pergunta/request/consulta espiritual.
        if (
            len(ft) >= 10
            and RE_POSITIVE_STATEMENT.search(ft)
            and not RE_QUESTION_CUES.search(ft)
            and not RE_REQUEST.search(ft)
            and not RE_LIKELY_PERSON_QUERY.search(ft)
        ):
            if len(real_stmt) < a.max_real_statement:
                real_stmt.append(text)
                seen_texts.add(ft)

    for text in real_q + real_q_chat:
        out_rows.append({"text": text, "label": "question", "src": "real"})
    for text in real_stmt:
        out_rows.append({"text": text, "label": "statement", "src": "real"})
    for text in real_noise:
        out_rows.append({"text": text, "label": "noise", "src": "real"})
    for text in real_req:
        out_rows.append({"text": text, "label": "request", "src": "real"})

    rng.shuffle(out_rows)
    with open(a.out, "w", encoding="utf-8") as fh:
        for r in out_rows:
            fh.write(json.dumps(r, ensure_ascii=False) + "\n")

    by_label = Counter(r["label"] for r in out_rows)
    by_src = Counter((r["src"], r["label"]) for r in out_rows)
    print(f"holdout lives excluídas: {len(holdout_lives)} | textos excluídos: {len(holdout_texts)}")
    print(f"saída: {a.out} ({len(out_rows)} linhas; sintético={synth_kept})")
    print("totais por classe:", dict(by_label))
    print("reais adicionados:", {k[1]: v for k, v in by_src.items() if k[0] == "real"})
    # Sanity check de zero vazamento
    leak = sum(1 for r in out_rows if fold(r["text"]) in holdout_texts)
    assert leak == 0, f"vazamento detectado: {leak}"
    print("verificação de vazamento: 0 textos em comum com o holdout ✓")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
