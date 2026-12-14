#!/usr/bin/env python3
"""Limpa o holdout aplicando as regras de rotulagem do usuário, de forma auditável.

Regras aplicadas (só em linhas que NÃO são `question`):
  A. Intenção de perguntar  -> question
     ("quero/preciso/vou/posso/gostaria ... pergunta/perguntar").
     NÃO converte frases *sobre* perguntas ("mandei a pergunta", "esse whatsapp é
     para fazer a pergunta") — essas continuam statement.
  B. Nome próprio completo  -> question  (regra do usuário: mensagem com nome de
     pessoa é uma pergunta; @handles NÃO contam como nome).
     Aplicada aos casos claros identificados (chat é todo minúsculo, então a
     detecção é por conteúdo confirmado, não por capitalização).

Escreve um NOVO arquivo versionado (nunca sobrescreve o original) e grava o campo
`review` em cada linha alterada. Imprime o diff completo.

Uso:
    python3 clean_holdout.py [--in datasets/validation-candidates-v2.jsonl]
                             [--out datasets/validation-candidates-v3.jsonl]
"""
from __future__ import annotations

import argparse
import json
import re
from collections import Counter

# Regra A: verbo de intenção + "pergunta/perguntar" (sem trocar frases *sobre* perguntas)
RE_INTENT = re.compile(
    r"\b(quero|preciso|vou|posso|gostaria|debo)\b[^.?!]{0,25}\b(pergunta|perguntar)\b",
    re.IGNORECASE,
)
# Regra B: nomes próprios completos confirmados (chat minúsculo => match por conteúdo).
# Em forma FOLD (sem acento), porque o match roda sobre fold(text).
NAME_SUBSTRINGS = ("thaina aparecida", "marisca carvalho")

# Regra C: correções pontuais de rótulos ambíguos da pré-rotulagem heurística
# (somente pontuação -> noise; imperativo "responde" -> request; narrativa
# "mandei a pergunta..." -> statement; perguntas diretas sem "?" -> question).
EXACT_OVERRIDES = {
    "?": ("noise", "noise:apenas pontuação (regra C)"),
    "mandei a pergunta na seta laranja pq ta subindo td hora": (
        "statement",
        "statement:relato sobre envio da pergunta, não é pergunta (regra C)",
    ),
    "responde no wpp maeee 🙏🏻": ("request", "request:imperativo à taróloga (regra C)"),
    "responde eu": ("request", "request:imperativo à taróloga (regra C)"),
    "esse whatsapp e para fazer a pergunta": ("question", "question:pergunta direta sem ? (regra C)"),
    "tem q paga para faz uma pergunta": ("question", "question:pergunta direta sem ? (regra C)"),
}


def fold(t: str) -> str:
    import unicodedata
    t = unicodedata.normalize("NFD", t)
    return "".join(c for c in t if unicodedata.category(c) != "Mn").lower()


def relabel(text: str, label: str):
    """Retorna (nova_label, review) ou None se não muda."""
    ft = fold(text).strip()
    if ft in EXACT_OVERRIDES:
        new_lab, review = EXACT_OVERRIDES[ft]
        if new_lab != label:
            return new_lab, review
        return None
    if label == "question":
        return None
    if RE_INTENT.search(ft):
        return "question", "question:intenção de perguntar (regra A)"
    if any(s in ft for s in NAME_SUBSTRINGS):
        return "question", "question:nome próprio completo (regra B)"
    return None


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--in", dest="inp", default="datasets/validation-candidates-v2.jsonl")
    ap.add_argument("--out", dest="out", default="datasets/validation-candidates-v3.jsonl")
    a = ap.parse_args()

    rows = [json.loads(l) for l in open(a.inp, encoding="utf-8") if l.strip()]
    before = Counter(r["label"] for r in rows)
    changes = []

    for r in rows:
        res = relabel(r["text"], r["label"])
        if res:
            new_label, review = res
            changes.append((r["text"], r["label"], new_label, review))
            r["label"] = new_label
            r["review"] = review

    with open(a.out, "w", encoding="utf-8") as f:
        for r in rows:
            f.write(json.dumps(r, ensure_ascii=False) + "\n")

    after = Counter(r["label"] for r in rows)
    print(f"entrada : {a.inp}  ({len(rows)} linhas)")
    print(f"saída   : {a.out}")
    print(f"\nmudanças ({len(changes)}):")
    for text, old, new, review in changes:
        print(f"  {old:>9s} -> {new:<9s} | {text[:60]}")
        print(f"            {review}")
    print("\ndistribuição antes:", dict(before))
    print("distribuição depois:", dict(after))


if __name__ == "__main__":
    main()