package monitor

import "strings"

// giftAliasPairs maps English TikTok gift names to PT-BR display names
// (bidirectional, normalized via foldText in init). Covers gifts.js plus
// common gifts from frontend/renderer.js so targets saved in either language
// always match incoming events regardless of catalog locale.
var giftAliasPairs = [][2]string{
	{"rose", "rosa"},
	{"white rose", "rosa branca"},
	{"heart", "coracao"},
	{"hand heart", "coracao de mao"},
	{"finger heart", "coracao de dedo"},
	{"love heart", "coracao de amor"},
	{"beating heart", "coracao batendo"},
	{"heartbeat", "batimento"},
	{"sunglasses", "oculos de sol"},
	{"mirror", "espelho"},
	{"cap", "bone"},
	{"hat", "chapeu"},
	{"money gun", "metralhadora de dinheiro"},
	{"galaxy", "galaxia"},
	{"lion", "leao"},
	{"helicopter", "helicoptero"},
	{"race car", "carro de corrida"},
	{"sports car", "carro esportivo"},
	{"rocket", "foguete"},
	{"confetti", "confete"},
	{"fireworks", "fogos de artificio"},
	{"disc", "disco"},
	{"disco", "discoteca"},
	{"gift box", "caixa de presente"},
	{"present box", "caixa de presente"},
	{"handbag", "bolsa"},
	{"crown", "coroa"},
	{"castle", "castelo"},
	{"whale", "baleia"},
	{"dolphin", "golfinho"},
	{"star", "estrela"},
	{"microphone", "microfone"},
	{"mic", "microfone"},
	{"basketball", "basquete"},
	{"football", "futebol americano"},
	{"soccer", "futebol"},
	{"soccer ball", "bola de futebol"},
	{"league ball", "bola da liga"},
	{"joker ball", "bola do coringa"},
	{"love bang", "bomba de amor"},
	{"love letter", "carta de amor"},
	{"i love you", "eu te amo"},
	{"applause", "palmas"},
	{"clap", "palmas"},
	{"kiss", "beijo"},
	{"hug", "abraco"},
	{"wave", "aceno"},
	{"wink", "piscadela"},
	{"party", "festa"},
	{"magic", "magica"},
	{"lucky", "sorte"},
	{"treasure", "tesouro"},
	{"money", "dinheiro"},
	{"coin", "moeda"},
	{"cash", "dinheiro"},
	{"dollar", "dolar"},
	{"butterfly", "borboleta"},
	{"ladybug", "joaninha"},
	{"bee", "abelha"},
	{"penguin", "pinguim"},
	{"owl", "coruja"},
	{"dog", "cachorro"},
	{"puppy", "cachorrinho"},
	{"cat", "gato"},
	{"kitten", "gatinho"},
	{"bunny", "coelho"},
	{"rabbit", "coelho"},
	{"bear", "urso"},
	{"teddy bear", "urso de pelucia"},
	{"monkey", "macaco"},
	{"frog", "sapo"},
	{"turtle", "tartaruga"},
	{"fish", "peixe"},
	{"shark", "tubarao"},
	{"octopus", "polvo"},
	{"crab", "caranguejo"},
	{"dinosaur", "dinossauro"},
	{"dragon", "dragao"},
	{"unicorn", "unicornio"},
	{"phoenix", "fenix"},
	{"eagle", "aguia"},
	{"bird", "passaro"},
	{"duck", "pato"},
	{"horse", "cavalo"},
	{"cow", "vaca"},
	{"pig", "porco"},
	{"sheep", "ovelha"},
	{"snake", "cobra"},
	{"elephant", "elefante"},
	{"giraffe", "girafa"},
	{"tiger", "tigre"},
	{"fox", "raposa"},
	{"wolf", "lobo"},
	{"hedgehog", "ourico"},
	{"snail", "caracol"},
	{"koala", "coala"},
	{"parrot", "papagaio"},
	{"beer", "cerveja"},
	{"cocktail", "coquetel"},
	{"coffee", "cafe"},
	{"cake", "bolo"},
	{"cake slice", "fatia de bolo"},
	{"ice cream", "sorvete"},
	{"burger", "hamburguer"},
	{"popcorn", "pipoca"},
	{"donut", "rosquinha"},
	{"doughnut", "rosquinha"},
	{"candy", "doce"},
	{"apple", "maca"},
	{"grapes", "uvas"},
	{"strawberry", "morango"},
	{"watermelon", "melancia"},
	{"cherry", "cereja"},
	{"lemon", "limao"},
	{"orange", "laranja"},
	{"coconut", "coco"},
	{"pineapple", "abacaxi"},
	{"mango", "manga"},
	{"juice", "suco"},
	{"milk", "leite"},
	{"tea", "cha"},
	{"wine", "vinho"},
	{"champagne", "champanhe"},
	{"bread", "pao"},
	{"cheese", "queijo"},
	{"egg", "ovo"},
	{"noodles", "macarrao"},
	{"rice", "arroz"},
	{"soup", "sopa"},
	{"hot dog", "cachorro-quente"},
	{"diamond", "diamante"},
	{"gold", "ouro"},
	{"gold bar", "barra de ouro"},
	{"jewelry", "joia"},
	{"necklace", "colar"},
	{"ring", "anel"},
	{"earrings", "brincos"},
	{"watch", "relogio"},
	{"boots", "botas"},
	{"dress", "vestido"},
	{"suit", "terno"},
	{"t-shirt", "camiseta"},
	{"key", "chave"},
	{"lock", "cadeado"},
	{"gift", "presente"},
	{"balloon", "balao"},
	{"umbrella", "guarda-chuva"},
	{"camera", "camera"},
	{"phone", "telefone"},
	{"trophy", "trofeu"},
	{"medal", "medalha"},
	{"flag", "bandeira"},
	{"map", "mapa"},
	{"compass", "bussola"},
	{"telescope", "telescopio"},
	{"book", "livro"},
	{"pencil", "lapis"},
	{"pen", "caneta"},
	{"guitar", "violao"},
	{"drum", "bateria"},
	{"trumpet", "trompete"},
	{"violin", "violino"},
	{"rainbow", "arco-iris"},
	{"sun", "sol"},
	{"moon", "lua"},
	{"cloud", "nuvem"},
	{"lightning", "raio"},
	{"rain", "chuva"},
	{"snow", "neve"},
	{"snowflake", "floco de neve"},
	{"leaf", "folha"},
	{"tree", "arvore"},
	{"cactus", "cacto"},
	{"mushroom", "cogumelo"},
	{"shell", "concha"},
	{"crystal", "cristal"},
	{"pearl", "perola"},
	{"drama queen", "rainha do drama"},
	{"flower", "flor"},
	{"bouquet", "buque"},
	{"bouquet flower", "buque de flores"},
	{"gift card", "cartao de presente"},
	{"perfume", "perfume"},
	{"bubble gum", "balinha"},
	{"heart me", "coracao pra mim"},
}

var giftAliasIndex map[string][]string

func init() {
	giftAliasIndex = make(map[string][]string, len(giftAliasPairs)*2)
	add := func(a, b string) {
		a = normalizeGiftName(a)
		b = normalizeGiftName(b)
		if a == "" || b == "" || a == b {
			return
		}
		for _, existing := range giftAliasIndex[a] {
			if existing == b {
				return
			}
		}
		giftAliasIndex[a] = append(giftAliasIndex[a], b)
	}
	for _, pair := range giftAliasPairs {
		add(pair[0], pair[1])
		add(pair[1], pair[0])
	}
}

// normalizeGiftName folds accents, normalizes apostrophes, lowercases and
// collapses runs of whitespace.
func normalizeGiftName(s string) string {
	s = strings.ReplaceAll(s, "\u2019", "'")
	s = strings.ReplaceAll(s, "\u2018", "'")
	s = foldText(s)
	return strings.Join(strings.Fields(s), " ")
}

// compactGiftName strips punctuation and spaces after folding accents so
// "Coração" -> "coracao" and "Coração-de-Dedo" -> "coracaodededo".
func compactGiftName(s string) string {
	folded := normalizeGiftName(s)
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, folded)
}

// giftNameVariants returns the normalized name plus all known EN/PT-BR aliases.
func giftNameVariants(name string) []string {
	norm := normalizeGiftName(name)
	if norm == "" {
		return nil
	}
	aliases := giftAliasIndex[norm]
	if len(aliases) == 0 {
		return []string{norm}
	}
	out := make([]string, 0, 1+len(aliases))
	out = append(out, norm)
	out = append(out, aliases...)
	return out
}
