#!/usr/bin/env python3
"""Gera exemplos sintéticos para o dataset do classificador de perguntas.

Fase 1b do plano (plans/pinned-correlation-training.md):
  - ~5.000 exemplos por classe (question, request, statement, noise), estilo
    chat de live TikTok PT-BR: erros de português, abreviações, repetições,
    emoji, falta de pontuação;
  - semente de variação: as 764 pins-pergunta reais (raw_pins.jsonl, rótulo
    humano) passam por perturbações de typo/abreviação;
  - o restante vem de templates com slots (pessoa/presente/ação/assunto/estado)
    preenchidos aleatoriamente (RNG com seed → reprodutível).

Mensagens reais SEM rótulo (raw_messages.jsonl) NÃO são usadas aqui: rótulo
automático distillaria o regex que queremos superar. Elas ficam para a
validação manual (Fase 1c) e para um holdout session-independent.

Uso:
  python3 ml/question/generate_synthetic.py [--per-class 5000] [--seed 42]

Saída (gitignored): ml/question/datasets/synthetic-v1.jsonl
  {"text": ..., "label": ..., "source": "template"|"pin_perturbation"}
"""
from __future__ import annotations

import argparse
import json
import os
import random
import re
import unicodedata

DATASET_DIR = os.path.join(os.path.dirname(os.path.abspath(__file__)), "datasets")

LABELS = ["question", "request", "statement", "noise"]

# ---------------------------------------------------------------------------
# Slots (preenchidos aleatoriamente; nomes genéricos, nunca PII real)
# ---------------------------------------------------------------------------
PESSOAS = [
    "@marquinhos", "@ananascimento", "meu brother", "a amiga", "a prima",
    "o vizinho", "fulano", "o cara do comentário", "meu ex", "a moça",
    "o streamer", "a moderadora", "meu seguidor", "o perfil",
]
PRESENTES = [
    "rosa", "Universo", "Leão", "braçadeiras", "foguete", "rock", "sorbete",
    "glass", "dynamic", "estrela", "bolinha", "coração",
]
ACOES = [
    "seguir", "curtir", "compartilhar", "entrar no grupo", "ativar o sininho",
    "mandar um oi", "pedir a música", "colar no link", "chamar ele",
    "marcar ele", "dar um follow", "entrar na live",
]
ASSUNTOS = [
    "o sorteio", "o link", "o próximo presente", "a live de amanhã",
    "o resultado", "o nome", "a música", "o convite", "o brinde",
    "a rifa", "o grupo", "o prêmio", "a lista", "o código",
]
ESTADOS = [
    "cansado", "feliz", "triste", "agitado", "sem sono", "com sono",
    "trabalhando", "estudando", "orando", "sofrendo", "na lua", " Vivo",
]
INTERJEICOES = ["eita", "nossa", "putz", "meu deus", "caramba", "oxente", "aff"]
EMOJIS = ["❤️", "🙏", "😂", "🔥", "😍", "👏", "✨", "💪"]
RISADAS = ["kkk", "kkkk", "kkkkk", "kkkkkk", "hahaha", "hahaha", "rsrs", "rs"]

# ---------------------------------------------------------------------------
# Templates por classe ({slot} preenchido aleatoriamente)
# ---------------------------------------------------------------------------
TEMPLATES: dict[str, list[str]] = {
    "question": [
        "alguém sabe {assunto}?",
        "{assunto} como faz?",
        "pq {assunto}?",
        "tem como {acao}?",
        "da pra {acao}?",
        "qual o nome de {assunto}?",
        "quando sai {assunto}?",
        "quem já {acao}?",
        "me diz uma coisa: {assunto}?",
        "{assunto} é verdade?",
        "como assim {assunto}?",
        "cadê {assunto}?",
        "onde acho {assunto}?",
        "vc sabe {assunto}?",
        "alguém {acao} ai?",
        "{assunto} ta liberado?",
        "é {assunto} que sai {hora}?",
        "pq {pessoa} {acao}?",
        "como que faz pra {acao}?",
        "tem {assunto}?",
        "{assunto} mudou?",
        "alguém explica {assunto}?",
        "então {assunto} é assim?",
        "{pessoa} sabe de {assunto}?",
        "to com duvida de {assunto}",
        "{assunto} já saiu?",
        "como funciona {assunto}?",
        "alguém tem {assunto}?",
        "pq ta {assunto}?",
        "{assunto} conta como?",
        "é só {acao} e pronto?",
        "alguém me responde: {assunto}?",
        "{hora} tem {assunto}?",
        "vc {acao}?",
        "to precisando saber {assunto}",
        "{assunto} tá como?",
        "alguém sabe me dizer {assunto}?",
        "deu certo {acao}?",
        "{assunto} é isso?",
        "alguém ta com {assunto}?",
    ],
    "request": [
        "manda um {presente} pra {pessoa}",
        "{pessoa} manda um {presente}",
        "segue eu, segue de volta",
        "me responde {pessoa}",
        "da um {presente} aí",
        "sobe esse {presente}",
        "{acao} pra ajudar",
        "comenta {assunto} ai",
        "cola no grupo",
        "mandei {presente}, segue eu",
        "alguém {acao}? to precisando",
        "{pessoa} da uma força",
        "compartilha ai",
        "marca ele ai",
        "to precisando de um {presente}",
        "alguém manda {assunto}?",
        "faz o favor de {acao}",
        "{acao} que é rápido",
        "manda um salve pra {pessoa}",
        "segue o perfil dele",
        "to contando com vc pra {acao}",
        "alguém já {acao}? precisa",
        "manda o link de {assunto}",
        "comenta {presente} ai",
        "da uma olhada em {assunto}",
        "responde ele {pessoa}",
        "to tentando {acao}, ajuda",
        "alguém do grupo pode {acao}?",
        "manda um {presente} q eu retribuo",
        "segue e volta que é importante",
        "{pessoa} fala com ele",
        "alguém tem {assunto}? precisa pra já",
        "cola na live e {acao}",
        "to precisando de {acao}",
        "manda pra {pessoa} que é ele q merece",
        "da uma força pra {assunto}",
        "alguém {acao} pelo amor de deus",
        "manda {assunto} no pv",
        "eu {acao} se vc {acao}",
        "{pessoa} responde essa",
    ],
    "statement": [
        "tô {estado}",
        "eu {acao} todo dia",
        "achei {assunto} interessante",
        "{assunto} é top",
        "boa noite {pessoa}",
        "hoje {assunto}",
        "to assistindo a live",
        "{interjeicao} {assunto}",
        "kkkk {assunto}",
        "suporte pro {pessoa}",
        "eu amo essa live",
        "{assunto} mudou minha vida",
        "to aqui todos os dias",
        "que live boa",
        "{estado} hoje",
        "eu e {acao} todo dia",
        "amei o {presente}",
        "{assunto} ta lindo",
        "to com {estado} de tanto {acao}",
        "essa {assunto} é perfeita",
        "eu confio no {pessoa}",
        "{interjeicao} que lindo",
        "hoje o {pessoa} caprichou",
        "to torcendo pelo {pessoa}",
        "essa live é sensacional",
        "{assunto} merecia mais",
        "eu {acao} e recomendo",
        "que {presente} lindo",
        "to viblando com {assunto}",
        "o {pessoa} é Nota 10",
        "eu amo {assunto}",
        "{assunto} é tudo de bom",
        "to aqui pra {acao}",
        "que dia difícil, {estado}",
        "eu {acao} sem parar",
        "{pessoa} merece o mundo",
        "to aprendendo com essa live",
        "essa comunidade é show",
        "{assunto} me animou",
        "eu voltarei amanhã",
    ],
    "noise": [
        "kkkkk",
        "kkkkkkkk",
        "oi",
        "oi linda",
        "oii",
        "salve",
        "primeiro",
        "!!!",
        "❤️❤️❤️",
        "{presente} {presente} {presente}",
        "aaaaaaaaa",
        "top",
        "sim",
        "nao",
        "booa",
        "{risada}",
        "{emoji}",
        "oioioi",
        "eae",
        "e aii",
        "lindaaa",
        "gostei",
        "mt bom",
        "perfeito",
        "Show",
        "hmmm",
        "aham",
        "é iso",
        "verdade",
        "paciencia",
        "kkkkkkkkkkk",
        "oi gente",
        "boa noite gente",
        "to aqui",
        "tamo juntas",
        "tamo juntos",
        "❤️",
        "🙏🙏🙏",
        "😂😂😂",
        "kkk rsrs",
        "opa",
        "olá",
        "bom dia",
        "boa tarde",
        "q iso",
        "nh nh",
        "huehuehue",
        "xd",
        "kkkk top",
    ],
}

# Slots extras usados só em format-time.
SLOT_EXTRA = {
    "hora": ["amanhã", "hoje à noite", "semana que vem", "já", "agora", " Hj"],
}

# ---------------------------------------------------------------------------
# Abreviações de chat (PT-BR) — aplicado antes das perturbações
# ---------------------------------------------------------------------------
ABBREV = {
    "você": "vc", "para": "pra", "muito": "mt", "porque": "pq",
    "obrigado": "obg", "obrigada": "obg", "olá": "oio", "também": "tb",
    "beleza": "blz", "estou": "to", "está": "tá", "não": "nao",
    "negócio": "negocio", "amanhã": "amanh", "já": "ja", "coisa": "coisa",
}

# ---------------------------------------------------------------------------
# Perturbadores (chat noise)
# ---------------------------------------------------------------------------

def _fold(text: str) -> str:
    text = unicodedata.normalize("NFD", text)
    return "".join(c for c in text if unicodedata.category(c) != "Mn")


def abbreviate(text: str, rng: random.Random) -> str:
    def sub(m: re.Match) -> str:
        w = m.group(0)
        lw = w.lower()
        if lw in ABBREV and rng.random() < 0.7:
            rep = ABBREV[lw]
            return rep.capitalize() if w.isupper() else rep
        return w
    return re.sub(r"[A-Za-zÀ-ÿ]+", sub, text)


def typo(text: str, rng: random.Random) -> str:
    """Duplica, remove ou troca caractere adjacente (erro de digitação)."""
    chars = list(text)
    if len(chars) < 4:
        return text
    op = rng.random()
    i = rng.randrange(1, len(chars) - 1)
    if op < 0.4:  # duplicar caractere: "booa", "neee"
        chars.insert(i, chars[i])
    elif op < 0.7:  # remover caractere: "boa NOTTE" -> "bo atte"
        del chars[i]
    else:  # transpor adjacentes: "retorne" -> "retnoe"
        if i + 1 < len(chars):
            chars[i], chars[i + 1] = chars[i + 1], chars[i]
    return "".join(chars)


def add_noise_suffix(text: str, rng: random.Random) -> str:
    r = rng.random()
    if r < 0.3:
        return text + " " + rng.choice(RISADAS)
    if r < 0.5:
        return text + rng.choice(EMOJIS)
    if r < 0.6:
        return text + "!"
    if r < 0.68:
        return text + "!!"
    return text


def perturb(text: str, rng: random.Random, *, allow_abbrev: bool = True) -> str:
    out = text
    if allow_abbrev and rng.random() < 0.5:
        out = abbreviate(out, rng)
    if rng.random() < 0.4:
        out = typo(out, rng)
    if rng.random() < 0.35:
        out = add_noise_suffix(out, rng)
    if rng.random() < 0.8:
        out = out.lower()
    return out.strip()


def fill(template: str, rng: random.Random) -> str:
    slots = dict(
        pessoa=rng.choice(PESSOAS),
        presente=rng.choice(PRESENTES),
        acao=rng.choice(ACOES),
        assunto=rng.choice(ASSUNTOS),
        estado=rng.choice(ESTADOS),
        interjeicao=rng.choice(INTERJEICOES),
        emoji=rng.choice(EMOJIS),
        risada=rng.choice(RISADAS),
    )
    slots.update(SLOT_EXTRA)
    try:
        return template.format(**slots)
    except KeyError:
        return template


# ---------------------------------------------------------------------------
# Geração
# ---------------------------------------------------------------------------

def load_pins(path: str) -> list[tuple[str, str]]:
    """Retorna (texto, live_id) das pins-pergunta reais.

    O live_id de origem acompanha a perturbação no registro sintético
    (campo pin_live_id): a montagem do dataset final exclui as perturbações
    das vidas usadas no holdout de validação (session-independent, sem
    vazamento de rótulos via pins).
    """
    if not os.path.exists(path):
        return []
    texts: list[tuple[str, str]] = []
    with open(path, encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if not line:
                continue
            rec = json.loads(line)
            t = str(rec.get("text", "")).strip()
            if t:
                texts.append((t, str(rec.get("live_id") or "")))
    return texts


def generate(per_class: int, seed: int, pins_path: str) -> dict[str, list[dict]]:
    rng = random.Random(seed)
    out: dict[str, list[dict]] = {lab: [] for lab in LABELS}
    seen: set[str] = set()

    def add(label: str, text: str, source: str,
            pin_live_id: str = "") -> bool:
        text = text.strip()
        if not text:
            return False
        key = _fold(text)
        if key in seen:
            return False
        seen.add(key)
        rec = {"text": text, "label": label, "source": source}
        if pin_live_id:
            rec["pin_live_id"] = pin_live_id
        out[label].append(rec)
        return True

    # 1) pins-pergunta reais → perturbações (classe question)
    pins = load_pins(pins_path)
    rounds = 0
    while pins and len(out["question"]) < per_class and rounds < 8:
        for pin, pin_live in pins:
            if len(out["question"]) >= per_class:
                break
            add("question", perturb(pin, rng), "pin_perturbation",
                pin_live_id=pin_live)
        rounds += 1

    # 2) templates → completa as 4 classes
    for label in LABELS:
        templates = TEMPLATES[label]
        guard = 0
        while len(out[label]) < per_class and guard < per_class * 60:
            guard += 1
            tpl = rng.choice(templates)
            text = fill(tpl, rng)
            # 30% dos templates também passam por perturbação leve
            if rng.random() < 0.3:
                text = perturb(text, rng, allow_abbrev=False)
            add(label, text, "template")

    return out


def main() -> int:
    ap = argparse.ArgumentParser(description="dataset sintético do classificador")
    ap.add_argument("--per-class", type=int, default=5000)
    ap.add_argument("--seed", type=int, default=42)
    ap.add_argument("--out", default=DATASET_DIR)
    args = ap.parse_args()

    pins_path = os.path.join(args.out, "raw_pins.jsonl")
    data = generate(args.per_class, args.seed, pins_path)

    os.makedirs(args.out, exist_ok=True)
    path = os.path.join(args.out, "synthetic-v1.jsonl")
    n = 0
    with open(path, "w", encoding="utf-8") as fh:
        for label in LABELS:
            for rec in data[label]:
                fh.write(json.dumps(rec, ensure_ascii=False) + "\n")
                n += 1

    for label in LABELS:
        n_pin = sum(1 for r in data[label] if r["source"] == "pin_perturbation")
        n_tpl = len(data[label]) - n_pin
        print(f"{label:10s}: {len(data[label]):5d} (pins={n_pin}, templates={n_tpl})")
    print(f"total: {n} → {path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())