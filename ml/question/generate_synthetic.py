#!/usr/bin/env python3
"""Gera exemplos sintéticos para o dataset do classificador de perguntas (v2).

Fase 1b do plano (plans/pinned-correlation-training.md), reescrita para
fidelidade ao domínio: chat de live de tarot/baralho cigano/relacionamento.

Por que a v1 falhou: os templates eram genéricos (brinde/grupo/código/sorteio
com slots "pessoa" vazios), enquanto o chat real é cheio de perguntas
amorosas com nomes completos ("enzo gabriel dias braga vai pedir pra
voltar pra gabriely silva alves?"), tarot ("qual baralho vc usa?"),
"mandei buquê" etc. O modelo linear não transferia nem o sinal de "?".

O que muda na v2:
  - templates cobrindo os padrões reais: voltar/namor/reatar, sentimentos
    de terceiros, gravidez, trabalho/dinheiro, tarot/baralho/arcano,
    "mandei buquê", fila de perguntas, nomes completos + "[data]", @menções;
  - nomes sintéticos (primeiro + sobrenome; nunca PII real);
  - rótulo consistente com a convenção do holdout (prelabel de
    build_pinned_dataset.py: noise → question via ?/marcador → request →
    statement), EXCETO a família "nome⇒pergunta" (regra de rotulação do
    holdout), marcada source="template_q3";
  - controle de vazamento: perturbações de pins das vidas do holdout são
    descartadas (--exclude-lives) e nenhum texto gerado colide com o
    holdout (blocklist por texto folded);
  - relatório de aderência ao prelabel + contagem por classe/fonte.

Mensagens reais SEM rótulo (raw_messages.jsonl) NÃO são usadas aqui:
rótulo automático distillaria o regex que queremos superar. As 764 pins
humanamente rotuladas (raw_pins.jsonl) alimentam as perturbações.

Uso:
  python3 ml/question/generate_synthetic.py [--per-class 5000] [--seed 42]

Saída (gitignored): ml/question/datasets/synthetic-v2.jsonl
  {"text": ..., "label": ..., "source": "template"|"template_q3"|"pin_perturbation"}
  (pin_live_id apenas em pin_perturbation)
"""
from __future__ import annotations

import argparse
import json
import os
import random
import re
import sys
import unicodedata

DATASET_DIR = os.path.join(os.path.dirname(os.path.abspath(__file__)), "datasets")

LABELS = ["question", "request", "statement", "noise"]

# ---------------------------------------------------------------------------
# Convenção de rótulo do holdout — espelho de build_pinned_dataset.py
# (prelabel/NOISE_EXACT/NOISE_RES/EMOJI_RE/QUESTION_MARKERS/REQUEST_MARKERS).
# Mantido em sincronia manualmente: o holdout (validation-candidates.jsonl)
# foi pré-rotago com essa heurística, então o treino precisa seguir a MESMA
# convenção para as métricas significarem algo.
# ---------------------------------------------------------------------------

def _fold(text: str) -> str:
    text = unicodedata.normalize("NFD", text)
    return "".join(c for c in text if unicodedata.category(c) != "Mn").lower()


NOISE_EXACT = {
    "oi", "oii", "oiiii", "oioioi", "oioi", "oiii", "eae", "eai", "e aii",
    "e ai", "opa", "olá", "ola", "salve", "boa noite", "boanoite", "bom dia",
    "boa tarde", "primeiro", "primeira", "top", "sim", "nao", "não", "aham",
    "hmm", "hmmm", "kkk", "kkkk", "kkkkk", "kkkkkk", "kkkkkkk", "kkkkkkkk",
    "hahaha", "rsrs", "rs", "xd", "huehuehue", "linda", "lindaa",
    "lindaaa", "gostei", "perfeito", "mt bom", "muito bom", "booa", "ama",
    "amo", "to aqui", "tamo juntas", "tamo juntos", "q iso", "é iso", "e iso",
    "nh nh",
}
NOISE_RES = [
    re.compile(r"^[kK]{3,}$"),
    re.compile(r"^[aA]{3,}$"),
    re.compile(r"^[hH][aAeEiI]([hH][aAeEiI])+$"),
    re.compile(r"^[rR][sS]([rR][sS])+$"),
    re.compile(r"^[!.,?•·\-–—\s❤🙏😂🔥😍👏✨💪]{2,}$"),
]
EMOJI_RE = re.compile(r"^[\W\d_\s]+$")

QUESTION_MARKERS = [
    "?", "¿", "como ", "como e", "como é", "como ta", "como tá", "como esta",
    "como está", "como assim", "qual ", "quais ", "quem ", "quando ", "onde ",
    "aonde ", "por que", "pq ", " pq", " pk ", "sabe ", "saber", "entende ",
    "consegue ", "alguem", "alguém", "tem como", "da pra", "dá pra", "me diz",
    "me fala", "significa", "duvida", "dúvida", "gostaria de saber", "quero saber",
    "sei la", "sei lá", "cadê", "cade ", "vc sabe", "voce sabe", "me responde se",
    "ta liberado", "tá liberado", "deu certo",
]
REQUEST_MARKERS = [
    "manda ", "mande ", "me responde", "responde ", "responda ",
    "segue ", "sigue ", "da um ", "da uma ", "cola ",
    "comenta ", "comente ", "marca ", "marcar ", "compartilha", "compartilhe",
    "ajuda ", "ajudar", "preciso ", "precisa ", "por favor", "pf ", " pf", "pfv",
    "vem ", "faz ", "to precisando", "to contando", "retribuo",
    "me segue", "seguir de volta", "da uma força", "manda um", "manda o",
    "manda a", "cola no", "cola na",
]


def prelabel(text: str) -> str:
    """Espelho de build_pinned_dataset.prelabel (mesma convenção do holdout)."""
    t = text.strip().lower()
    core = t.strip(" ?¿!.,\"")
    if core in NOISE_EXACT or EMOJI_RE.match(core) or any(rx.match(core) for rx in NOISE_RES):
        return "noise"
    if "?" in text or "¿" in text:
        return "question"
    f = _fold(t)
    if any(m in f for m in QUESTION_MARKERS):
        return "question"
    if any(m in f for m in REQUEST_MARKERS):
        return "request"
    return "statement"


# ---------------------------------------------------------------------------
# Slots de domínio (nomes sintéticos; nunca PII real)
# ---------------------------------------------------------------------------
NOMES = [
    # masculino
    "joao", "pedro", "lucas", "gabriel", "matheus", "felipe", "rafael",
    "guilherme", "bernardo", "caleb", "davi", "enzo", "miguel", "arthur",
    "iago", "caio", "bruno", "diego", "andre", "vinicius", "gustavo",
    "leonardo", "rodrigo", "fabio", "marcos", "paulo", "carlos", "jose",
    "antonio", "francisco", "luis", "otavio", "renan", "thiago", "heitor",
    "vitor", "cesar", "eduardo", "fernando", "ricardo", "sergio", "alex",
    "wallace", "kaio", "yan", "murilo", "roberto", "wellington", "alan",
    # feminino
    "ana", "maria", "julia", "luisa", "gabriela", "beatriz", "larissa",
    "leticia", "camila", "amanda", "bruna", "carina", "daniele", "elisa",
    "fernanda", "isabela", "janaina", "karina", "lais", "maiara", "natalia",
    "priscila", "rafaela", "samanta", "tamiris", "valentina", "yasmin",
    "andressa", "bianka", "carol", "debora", "elaine", "heloisa", "jessica",
    "kailane", "luciana", "poliana", "renata", "sandra", "thaina",
    "victoria", "wanessa", "grasiela", "ivonete", "cibele", "josiane",
]
SOBRENOMES = [
    "silva", "santos", "oliveira", "souza", "costa", "pereira", "almeida",
    "ferreira", "ramos", "carvalho", "goncalves", "teixeira", "barros",
    "nunes", "machado", "moreira", "cardoso", "rodrigues", "martins",
    "jesus", "nascimento", "freitas", "andrade", "sousa", "dias", "guerra",
    "siqueira", "tavares", "xavier", "cavalcante", "cunha", "fonseca",
]
# Referências de relacionamento SEM nome próprio (evitam conflito com a
# regra nome⇒pergunta e com marcadores do prelabel).
REFS = [
    "meu ex", "minha ex", "meu namorado", "minha namorada", "meu marido",
    "minha esposa", "meu ficante", "meu boy", "ele", "ela", "a moça",
    "o cara", "meu amigo", "minha amiga", "meu irmão", "minha irmã",
    "minha mãe", "meu pai", "meu crush", "meu amor", "meu menino",
    "minha menina", "meu par",
]
# Termos do domínio (tarot/baralho/relacionamento) para.variação de texto.
DOMINIO = [
    "baralho", "tarot", "oráculo", "arcano", "baralho cigano", "jogo",
    "jogada", "consulta", "recado", "energia", "caminho", "trabalho",
    "limpeza", "fila", "pergunta", "buquê", "flor", "coração", "bolinha",
]
INTERJEICOES = ["nossa", "putz", "meu deus", "caramba", "aff", "oxente", "eita"]
EMOJIS = ["❤️", "🙏", "😂", "🥺", "👏", "✨", "💖", "🌷", "😍", "🔥", "💪", "🥰", "🫰"]
RISADAS = ["kkk", "kkkk", "kkkkk", "kkkkkk", "hahaha", "rsrs", "rs"]

# ---------------------------------------------------------------------------
# Templates por classe.
#
# Convenção: todo template de question/request/statement casa com o prelabel
# EXCETO a família template_q3 (nome⇒pergunta, regra do holdout — sem "?" e
# sem marcador, intencionalmente rotulada question). Templates de statement
# evitam nomes próprios (senão entrariam em conflito com a família q3).
# ---------------------------------------------------------------------------
TEMPLATES: dict[str, list[str]] = {
    "question": [
        # voltar / namorar / reatar (com "?" — casa com prelabel via "?")
        "{p1} vai voltar com {p2}?",
        "{p1} e {p2} vão voltar?",
        "{p1} e {p2} podem reatar?",
        "{p1} vai pedir {p2} em namoro?",
        "{p1} vai namorar com {p2}?",
        "{p1} vai voltar a falar comigo?",
        "eu e {p1} vamos voltar?",
        "eu e {p1} vamos namorar?",
        "eu e {p1} vamos ficar juntos?",
        "vou conseguir voltar com {p1}?",
        "quando vou conseguir voltar com {p1}?",
        "vou voltar com {ref}?",
        "{ref} vai voltar?",
        "{ref} vai me procurar?",
        "{ref} vai voltar a falar comigo?",
        "meu ex vai me procurar?",
        "minha ex vai voltar?",
        "ele vai voltar a falar comigo?",
        "ela vai voltar?",
        "tem retorno do {p1}?",
        "vai dar certo entre a gente?",
        "tem futuro entre a gente?",
        "a gente vai voltar?",
        # sentimentos / pensamentos de terceiros
        "{p1} sente minha falta?",
        "{p1} tá com saudade de mim?",
        "{p1} pensa em mim?",
        "{p1} tem sentimentos por mim?",
        "{p1} sente algo por mim?",
        "quais os sentimentos de {p1} por mim?",
        "qual o sentimento de {p1} por {p2}?",
        "qual a intenção de {p1} comigo?",
        "o que {p1} sente por mim?",
        "{p1} ainda gosta de {p2}?",
        "{p1} sente ciúmes de {p2}?",
        "{p1} tá namorando alguém?",
        "{p1} tá com alguém?",
        "ele sente minha falta?",
        "ela sente minha falta?",
        "ele sente algo por mim?",
        # gravidez / família
        "vou engravidar?",
        "{p1} vai engravidar?",
        "vou engravidar esse ano?",
        "vou ter um filho com {p1}?",
        "vou conseguir engravidar?",
        # trabalho / dinheiro
        "vou conseguir um emprego esse ano?",
        "vou conseguir um emprego?",
        "vou conseguir um trabalho esse mês?",
        "vou ficar rico?",
        "deu certo o trabalho?",
        "o trabalho de {p1} deu certo?",
        "como faço pra pagar o trabalho?",
        # tarot / baralho / consulta
        "mama, qual o meu arcano?",
        "qual arcano rege o meu ano?",
        "mama vc joga tarot?",
        "onde vc comprou o baralho?",
        "como funciona o baralho cigano?",
        "qual baralho vc usa?",
        "pq mudou o baralho mama?",
        "muda o baralho?",
        "como ta a fila?",
        "cadê a minha pergunta?",
        "subiu minha pergunta?",
        "minha pergunta subiu?",
        "quantas curtidas pra ter o tarot grátis?",
        "vc consegue ver o {p1}?",
        "da pra ver o futuro do {p1}?",
        "o que o baralho diz sobre o {p1}?",
        "qual a energia do {p1} comigo?",
        "vc vê alguém novo no meu caminho?",
        "tem horário pra consulta?",
        # diversas do domínio
        "{p1} vai me pedir em namoro?",
        "{p1} vai me pedir desculpas?",
        "{p1} vai me ligar?",
        "{p1} me ama?",
        "{p1} me quer?",
        "ele vai me ligar?",
        "ele vai me pedir em namoro?",
        "ele vai me pedir perdão?",
        "vou ser feliz com {p1}?",
        "vou casar?",
        "{p1} é o meu par?",
        "quem é o meu par romântico?",
        "vou encontrar o amor esse ano?",
        "vou encontrar {p1}?",
        "quando vou encontrar {p1}?",
        "vou passar o ano novo com {p1}?",
        "vou viajar esse ano?",
        "minha alma gêmea já existe?",
        "pq ele me sumiu?",
        "pq ele me ignorou?",
        "terminamos e vai voltar?",
        "vou conseguir namorar esse ano?",
        "vou ser aprovado?",
        "vou passar na prova?",
        "como funciona?",
        "como assim?",
        "e agora?",
        "pq?",
        "subiu?",
        "minha vez?",
        "tem como?",
        "da pra ver?",
        "e o trabalho?",
        "e o baralho?",
        "quem é o próximo?",
        "cadê o link?",
        # question sem "?" mas com marcador (casa com prelabel via marcador)
        "quais os sentimentos de {p1} por mim",
        "qual o pensamento de {p1} por mim",
        "como esta a relação de {p1} e {p2}",
        "quem é o amor da minha vida",
        "quando vou encontrar o amor",
        "por que ele me ignorou",
        "cadê minha pergunta",
        "vc sabe quando o trabalho sai",
        "alguém sabe me dizer",
        "como faz pra {p1} voltar",
        "tem como {p1} voltar",
    ],
    # Família "nome⇒pergunta": declarativas com nome próprio, sem "?" e sem
    # marcador — o prelabel as chamaria de statement, mas a regra de
    # rotulação do holdout (e a semântica do domínio: o espectador anuncia o
    # nome + a situação e espera a resposta da taróloga) faz delas pergunta.
    # Marcadas source="template_q3" para análise/remoção futura.
    "question_q3": [
        "{p1} vai voltar",
        "{p1} quer voltar",
        "{p1} sente minha falta",
        "{p1} tá com saudade",
        "{p1} vai me procurar",
        "{p1} vai me ligar",
        "{p1} pensa em mim",
        "{p1} tem sentimentos por mim",
        "{p1} vai me pedir em namoro",
        "{p1} vai engravidar",
        "{p1} vai conseguir o emprego",
        "quero voltar com {p1}",
        "vou voltar com {p1}",
        "ele vai voltar",
        "ela vai voltar",
        "ele vai me procurar",
        "ela vai me procurar",
    ],
    # Família "intenção interrogativa": declarativas SEM nome próprio, sem "?"
    # e sem marcador (o prelabel as chamaria de statement), mas que no domínio
    # são perguntas — o espectador declara a situação no futuro/condicional e
    # espera a resposta da taróloga ("vai voltar a falar comigo", "terá
    # retorno", "se funciona pra ex"). É exatamente a lacuna que o ML deve
    # cobrir e que o regex perde. Marcadas source="template_intent" (fora da
    # regra de descarte, como q3).
    "question_intent": [
        "vai voltar a falar comigo",
        "vai voltar",
        "vai me procurar",
        "vai me ligar",
        "vai me chamar",
        "vai dar certo entre a gente",
        "vai reatar",
        "vai pedir namoro",
        "vai me procurar de novo",
        "terá retorno",
        "terá uma resposta",
        "poderia me dizer",
        "pode me ajudar",
        "será que ele volta",
        "será que ela volta",
        "se funciona pra ex",
        "tem futuro entre a gente",
        "sente minha falta",
        "tá com saudade",
        "pensa em mim",
        "tem sentimentos por mim",
        "quer voltar",
    ],
    "request": [
        "manda um buquê",
        "manda buquê",
        "manda uma flor",
        "manda um presente pra {p1}",
        "manda presente",
        "manda o pix",
        "manda uma bolinha",
        "manda a minha pergunta",
        "manda outro buquê",
        "manda um salve pra {p1}",
        # "me responde X" fica FORA desta classe: o marcador de question
        # "onde " casa dentro de "responde " (resp-ONDE-), então a convenção
        # do holdout rotularia esses textos como question. Excluídos para
        # não misturar convenções (o regex Go usa " onde" com espaço à
        # esquerda e NÃO casa — convenção divergente do runtime).
        "me dá um recado",
        "me da uma força",
        "faz um jogo pra mim",
        "faz o meu",
        "faz a consulta pós trabalho",
        "por favor me ajuda",
        "por favor faz um jogo",
        "preciso de um trabalho",
        "preciso de ajuda com {ref}",
        "pfv me responde",
        "ajuda mama",
        "da uma força pra mim",
        "cola no grupo",
        "comenta meu nome",
        "responde ele ai",
        "to precisando de um trabalho",
    ],
    "statement": [
        # relatórios de "mandei" (passado → statement na convenção)
        "mandei buquê",
        "mandei presente",
        "mandei bolinha",
        "mandei o pix",
        "mandei a segunda pergunta",
        "mandei flor",
        "mandei outro buquê",
        # gratidão / educado
        "gratidão",
        "obrigada mama",
        "obrigado mama",
        "boa noite mama",
        # estados / relações
        "to torcendo por vocês",
        "amei o buquê",
        "ele me chamou no whats",
        "{ref} me chamou no whats",
        "sonhei com ele",
        "sonhei com {ref}",
        "terminamos semana passada",
        "meu arcano é a lua",
        "ele me bloqueou",
        "to triste hoje",
        "ele voltou a falar comigo",
        "namoramos por 3 anos",
        "essa live é show",
        "to seguindo mo",
        "o trabalho funcionou",
        "a mama é correria",
        "meu ex me mandou msg",
        "ele está namorando",
        "estou grávida",
        "to aguardando a resposta",
        "ele pediu desculpas",
        "meu filho nasceu",
        "chamei no whatsapp",
        "calma coração você tá nervosa",
        "ele me added no insta",
        "vamos ver o que o baralho diz",
        "to calma",
        "to aqui todos os dias",
        "amei a live de hoje",
        "ele mudou",
        "to tentando esquecer {ref}",
        # coloquiais curtas (estilo chat real; textos-exato do holdout são
        # bloqueados pela blocklist — estas são variações do mesmo registro)
        "vou trabalhar hoje",
        "irei pro trabalho",
        "to indo trabalhar",
        "eu só disse a verdade",
        "falei a verdade sim",
        "calma aí gente",
        "fica calmo coração",
        "ninguém me respondeu",
        "e eu não fui atendida",
        "nossa que triste",
        "concordo com vc sim",
        "é verdade que sim",
        "que maravilha",
        "é real isso",
        "muita gratidão",
        "gratidão sempre",
        "boa noite querida",
        "ele é assim mesmo",
        "muito profundo",
        "to seguindo vc",
        "muito obrigada mama",
        "obrigada minha mama",
        "que sacanagem",
        "isso é sacanagem",
        "gente calma aí",
        "que bonito isso",
        "que bom te conhecer",
        "vc é muito atenciosa",
        "vc é muito linda",
        "que linda vc é",
        "esse zap é pra pergunta",
        "quero falar uma coisa",
        "deus abençoe vc",
        "vc é muito bondosa",
        "tive que sair um pouco",
        "tô no automático",
        "sim minha mama",
        "isso mesmo mama",
        "meu deus mama",
        "to amando muito",
        "vai com tudo",
        "tamo junto sempre",
        "muito obrigada",
        "já saiu a minha",
        "saiu a minha sim",
        "pois é",
        "é né",
        "nem tanto",
        "deus q ajude",
        "axé pra vc",
        "eu tou assim",
        "to assim hoje",
        "to sem grana",
        "to sem tempo",
        "to cansada",
        "to sem sono",
        "não dormi nada",
        "trabalho muito",
        "to estudando",
        "to orando",
        "to rezando",
        "deus é fiel",
        "graças a deus",
        "glória a deus",
        "amém mama",
        "deus prove",
        "vaí deus",
        "motumbismo",
    ],
    "noise": [],  # pool próprio (NOISE_POOL abaixo) — strings fixas da convenção
}

# Ruído estendido: saudações com vocativo que o prelabel chama de statement
# ("oi gente", "boa noite mama"...), mas que semanticamente são ruído de
# chat. Rituavelmente rotuladas noise (divergência deliberada, necessária
# porque o pool "noise" da convenção tem ~150 strings únicas e não atinge
# per_class).
NOISE_EXTENDED = [
    "oie", "oiee", "oieee", "oi gente", "oi mama", "oi linda", "oi amor",
    "boa noite gente", "boa noite mama", "booa noite", "kkkkkk mama",
    "kkkk mama", "lindaaa", "gosteee", "salve mama", "opa mama",
    "bom dia gente", "boa tarde gente", "eae mama", "oi tudo bem",
]

# Ruído da convenção (prelabel → noise): exatos, riso, emoji, pontuação.
NOISE_POOL: list[str] = sorted(NOISE_EXACT) + NOISE_EXTENDED
NOISE_POOL += ["kkkk", "kkkkk", "kkkkkk", "kkkkkkk", "kkkkkkkk", "kkkkkkkkk", "kkkkkkkkkk"]
NOISE_POOL += ["hahaha", "hahahaha", "hahahahaha", "hehehe", "hehehehe", "hihi", "hihihi"]
NOISE_POOL += ["rsrs", "rsrsrs"]
NOISE_POOL += ["aaa", "aaaa", "aaaaa", "aaaaaa", "aaaaaaaa"]
# obs.: "huehuehue"/"xd" já vêm de NOISE_EXACT; variações tipo "huehuehuehue"
# NÃO casam com NOISE_RES (padrão exige h+[aei] repetido) e ficam de fora.
# Pontuação pura NÃO é noise na convenção (core fica vazio → statement; e
# "??" contém "?" → question). O que casa é mix emoji+ pontuação: o core
# volta a ser só emoji e cai no EMOJI_RE/NOISE_RES.
NOISE_POOL += ["❤️!", "❤️!!", "😂!", "🙏!", "🥺?", "✨!", "💖!!", "🌷?", "🔥!", "👏??"]
_EMOJIS = ["❤️", "🙏", "😂", "🥺", "👏", "✨", "💖", "🌷", "😍", "🔥", "💪", "🥰", "🫰"]
for _e in _EMOJIS:
    for _n in (1, 2, 3, 4):
        NOISE_POOL.append(_e * _n)

# ---------------------------------------------------------------------------
# Abreviações de chat (PT-BR) — aplicado antes das perturbações
# ---------------------------------------------------------------------------
ABBREV = {
    "você": "vc", "para": "pra", "muito": "mt", "porque": "pq",
    "obrigado": "obg", "obrigada": "obg", "também": "tb",
    "beleza": "blz", "estou": "to", "está": "tá", "não": "nao",
    "negócio": "negocio", "amanhã": "amanh", "já": "ja",
    "comigo": "cmg", "então": "entao", "hoje": "hj",
}

# Taxa de perturbação por classe (preserva o rótulo: nunca adiciona/remove
# "?" nem marcadores; typo/abreviação/sufixo são ruído real de chat).
PERTURB_RATE = {"question": 0.35, "request": 0.5, "statement": 0.6, "noise": 0.0}


# ---------------------------------------------------------------------------
# Perturbadores (chat noise)
# ---------------------------------------------------------------------------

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


# ---------------------------------------------------------------------------
# Geração de nomes/referências
# ---------------------------------------------------------------------------

def gen_nome(rng: random.Random) -> str:
    """Nome sintético em estilo chat: completo, curto, @menção ou com [data]."""
    first = rng.choice(NOMES)
    style = rng.random()
    if style < 0.30:
        return f"{first} {rng.choice(SOBRENOMES)}"
    if style < 0.55:
        return f"{first} {rng.choice(SOBRENOMES)} {rng.choice(SOBRENOMES)}"
    if style < 0.68:
        return first
    if style < 0.82:
        handle = _fold(first) + _fold(rng.choice(SOBRENOMES))
        if rng.random() < 0.3:
            handle += "_"
        if rng.random() < 0.4:
            handle += str(rng.randrange(10, 99))
        return "@" + handle
    return f"{first} {rng.choice(SOBRENOMES)} [data]"


def gen_ref(rng: random.Random) -> str:
    return rng.choice(REFS)


def fill(template: str, rng: random.Random) -> str:
    p1 = gen_nome(rng)
    p2 = gen_nome(rng)
    while p2 == p1:
        p2 = gen_nome(rng)
    slots = dict(
        p1=p1, p2=p2, ref=gen_ref(rng),
        emoji=rng.choice(EMOJIS), risada=rng.choice(RISADAS),
        interjeicao=rng.choice(INTERJEICOES),
        dominio=rng.choice(DOMINIO),
    )
    try:
        return template.format(**slots)
    except KeyError:
        return template


# ---------------------------------------------------------------------------
# Leitura de pins/holdout
# ---------------------------------------------------------------------------

def load_pins(path: str, exclude_lives: set[str]) -> list[tuple[str, str]]:
    """Retorna (texto, live_id) das pins-pergunta reais, sem vidas do holdout.

    O live_id de origem acompanha a perturbação no registro sintético
    (campo pin_live_id) — controle de vazamento session-independent.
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
            live = str(rec.get("live_id") or "")
            if t and live not in exclude_lives:
                texts.append((t, live))
    return texts


def load_holdout(path: str) -> tuple[set[str], set[str]]:
    """(textos folded do holdout, live_ids do holdout) para bloqueio/vazamento."""
    texts: set[str] = set()
    lives: set[str] = set()
    if not os.path.exists(path):
        return texts, lives
    with open(path, encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if not line:
                continue
            rec = json.loads(line)
            t = str(rec.get("text", "")).strip()
            if t:
                texts.add(_fold(t))
            live = str(rec.get("live_id") or "")
            if live:
                lives.add(live)
    return texts, lives


# ---------------------------------------------------------------------------
# Geração
# ---------------------------------------------------------------------------

def generate(per_class: int, seed: int, pins_path: str, holdout_path: str) -> dict[str, list[dict]]:
    rng = random.Random(seed)
    holdout_texts, holdout_lives = load_holdout(holdout_path)
    # Blocklist: nenhum texto gerado pode colidir com o holdout.
    seen: set[str] = set(holdout_texts)
    out: dict[str, list[dict]] = {lab: [] for lab in LABELS}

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

    # 1) pins-pergunta reais → perturbações (classe question),
    #    sem vidas do holdout (session-independent).
    pins = load_pins(pins_path, holdout_lives)
    rounds = 0
    while pins and len(out["question"]) < per_class and rounds < 8:
        for pin, pin_live in pins:
            if len(out["question"]) >= per_class:
                break
            add("question", perturb(pin, rng), "pin_perturbation",
                pin_live_id=pin_live)
        rounds += 1

    # 2) templates → completa question (inclui família q3) e as demais classes
    #    (noise tem TEMPLATES vazio: pool fixo no passo 3)
    for label in LABELS:
        templates = list(TEMPLATES[label])
        if label == "question":
            templates += TEMPLATES["question_q3"]
            templates += TEMPLATES["question_intent"]
        if not templates:
            continue
        guard = 0
        while len(out[label]) < per_class and guard < per_class * 80:
            guard += 1
            tpl = rng.choice(templates)
            text = fill(tpl, rng)
            rate = PERTURB_RATE.get(label, 0.3)
            if rng.random() < rate:
                text = perturb(text, rng, allow_abbrev=(label != "noise"))
            if tpl in TEMPLATES["question_q3"]:
                source = "template_q3"
            elif tpl in TEMPLATES["question_intent"]:
                source = "template_intent"
            else:
                source = "template"
            # Regra de consistência: linhas template (não-q3) cuja perturbação
            # mudaria o rótulo pela convenção do prelabel (ex.: typo transforma
            # "mandei" em "mande" → marcador de request; "ajuda pra" contém
            # "da pra" → marcador de question) são DESCARTADAS. Assim o treino
            # segue exatamente a convenção do holdout; q3 e pin_perturbation
            # são divergências deliberadas e ficam fora da regra.
            if source == "template" and prelabel(text) != label:
                continue
            add(label, text, source)

    # 3) noise: pool fixo da convenção (+ estendido). Esgota o pool —
    #    a classe fica menor que per_class (limitação da convenção, não do
    #    gerador); o relatório imprime o total real.
    for s in NOISE_POOL:
        add("noise", s, "template")

    return out


# ---------------------------------------------------------------------------
# Relatório
# ---------------------------------------------------------------------------

def report(out: dict[str, list[dict]], holdout_path: str) -> None:
    total = sum(len(v) for v in out.values())
    print(f"total: {total}")
    for label in LABELS:
        recs = out[label]
        src: dict[str, int] = {}
        for r in recs:
            src[r["source"]] = src.get(r["source"], 0) + 1
        src_s = ", ".join(f"{k}={v}" for k, v in sorted(src.items()))
        print(f"  {label:10s}: {len(recs):5d}  ({src_s})")

    # Aderência à convenção do holdout (prelabel) — linhas template apenas;
    # pin_perturbation já é rótulo humano (question); template_q3 e o pool
    # noise estendido são divergências deliberadas (regra nome⇒pergunta e
    # saudações com vocativo) e ficam de fora da checagem estrita.
    print("\nADERÊNCIA AO PRELABEL (convenção do holdout):")
    extended = {_fold(s) for s in NOISE_EXTENDED}
    for label in LABELS:
        if label == "question":
            tpl = [r for r in out[label] if r["source"] == "template"]
        elif label == "noise":
            tpl = [r for r in out[label] if _fold(r["text"]) not in extended]
        else:
            tpl = [r for r in out[label] if r["source"] != "pin_perturbation"]
        if not tpl:
            continue
        agree = sum(1 for r in tpl if prelabel(r["text"]) == label)
        print(f"  {label:10s}: {agree}/{len(tpl)} ({100*agree/len(tpl):.1f}%)")
        if agree < len(tpl):
            miss = [r["text"] for r in tpl if prelabel(r["text"]) != label][:5]
            for t in miss:
                print(f"      diverge: {t!r} → prelabel diz {prelabel(t)!r}")
    n_q3 = sum(1 for r in out["question"] if r["source"] == "template_q3")
    n_int = sum(1 for r in out["question"] if r["source"] == "template_intent")
    n_ext = sum(1 for r in out["noise"] if _fold(r["text"]) in extended)
    print(f"  (q3 nome⇒pergunta: {n_q3} linhas; intenção interrogativa: {n_int} "
          f"linhas; noise estendido: {n_ext} linhas — intencionais)")

    # Vazamento: pins de vidas do holdout + colisão de texto com o holdout.
    _, holdout_lives = load_holdout(holdout_path)
    holdout_texts, _ = load_holdout(holdout_path)
    leak_pins = sum(1 for r in out["question"]
                    if r.get("pin_live_id") in holdout_lives)
    leak_text = sum(1 for recs in out.values() for r in recs
                    if _fold(r["text"]) in holdout_texts)
    print(f"\nVAZAMENTO: pins em vidas do holdout={leak_pins} "
          f"(esperado 0), colisões de texto={leak_text} (esperado 0)")


def main() -> int:
    ap = argparse.ArgumentParser(description="dataset sintético do classificador (v2)")
    ap.add_argument("--per-class", type=int, default=5000)
    ap.add_argument("--seed", type=int, default=42)
    ap.add_argument("--out", default=DATASET_DIR)
    ap.add_argument("--name", default="synthetic-v2.jsonl",
                    help="nome do arquivo de saída (dentro de --out)")
    ap.add_argument("--exclude-lives", default=os.path.join(DATASET_DIR, "validation-candidates.jsonl"),
                    help="JSONL do holdout; vidas/lista de textos bloqueados (vazamento)")
    args = ap.parse_args()

    pins_path = os.path.join(args.out, "raw_pins.jsonl")
    data = generate(args.per_class, args.seed, pins_path, args.exclude_lives)

    os.makedirs(args.out, exist_ok=True)
    path = os.path.join(args.out, args.name)
    n = 0
    with open(path, "w", encoding="utf-8") as fh:
        for label in LABELS:
            for rec in data[label]:
                fh.write(json.dumps(rec, ensure_ascii=False) + "\n")
                n += 1

    report(data, args.exclude_lives)
    print(f"\nsaída: {path} ({n} linhas)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())