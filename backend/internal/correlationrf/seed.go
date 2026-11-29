package correlationrf

import (
	"fmt"
	"sync"
)

var (
	seedOnce   sync.Once
	seedForest *Forest
	seedData   []Sample
)

type seedScenario struct {
	gift       GiftInput
	candidates []CandidateInput
	positiveAt int // -1 means every candidate is noise (label=0)
}

func boolPtr(b bool) *bool { return &b }

// SeedSamples returns canonical, privacy-free training scenarios covering real
// PT-BR TikTok Live target-gift patterns with orthogonal follower/tag/length
// variations so trees split on causal authorship, intent and timing features.
func SeedSamples() []Sample {
	seedOnce.Do(initSeed)
	out := make([]Sample, len(seedData))
	copy(out, seedData)
	return out
}

// DefaultSeedForest returns the deterministic cold-start Random Forest.
func DefaultSeedForest() *Forest {
	seedOnce.Do(initSeed)
	return seedForest
}

func initSeed() {
	const t0 int64 = 1_700_000_000_000
	base := []seedScenario{
		// 1. Pergunta curta direta (2-3 palavras, delta=0s, seguidor desconhecido)
		{
			gift: GiftInput{UniqueID: "alice", Nickname: "Alice", GiftName: "Rosa", Diamonds: 1, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "alice", Nickname: "Alice", Comment: "como vai?", Timestamp: t0},
			},
			positiveAt: 0,
		},
		// 2. Pergunta curta (3 palavras) vs estranho perguntando antes
		{
			gift: GiftInput{UniqueID: "alice", Nickname: "Alice", GiftName: "Rosa", Diamonds: 1, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "bob", Nickname: "Bob", Comment: "como vai?", Timestamp: t0 - 4000, IsFollower: boolPtr(true)},
				{UniqueID: "alice", Nickname: "Alice", Comment: "qual sua religiao?", Timestamp: t0 - 500},
			},
			positiveAt: 1,
		},
		// 3. Pergunta real antes do presente + meta-comentário "mandei a rosa? foi?" depois
		{
			gift: GiftInput{UniqueID: "paula", Nickname: "Paula", GiftName: "Rosa", Diamonds: 1, StreakStartedAt: t0 - 2000, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "bob", Nickname: "Bob", Comment: "qual o horario da live?", Timestamp: t0 - 15000},
				{UniqueID: "paula", Nickname: "Paula", Comment: "qual versiculo fala sobre ansiedade?", Timestamp: t0 - 14000},
				{UniqueID: "paula", Nickname: "Paula", Comment: "mandei a rosa? foi?", Timestamp: t0 - 1000},
			},
			positiveAt: 1,
		},
		// 4. Saudação inicial ("oi galera") + pergunta real do mesmo doador
		{
			gift: GiftInput{UniqueID: "marcos", Nickname: "Marcos", GiftName: "Rosa", Diamonds: 1, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "marcos", Nickname: "Marcos", Comment: "oi galera", Timestamp: t0 - 10000},
				{UniqueID: "marcos", Nickname: "Marcos", Comment: "qual a sua opiniao?", Timestamp: t0 - 1000},
			},
			positiveAt: 1,
		},
		// 5. Pedido imperativo de música sem '?' + risada depois
		{
			gift: GiftInput{UniqueID: "carlos99", Nickname: "Carlos", GiftName: "Microfone", TargetTag: "música", Diamonds: 5, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "carlos99", Nickname: "Carlos", Comment: "boa noite galera", Timestamp: t0 - 45000},
				{UniqueID: "carlos99", Nickname: "Carlos", Comment: "toca evidencias por favor", Timestamp: t0 - 8000},
				{UniqueID: "carlos99", Nickname: "Carlos", Comment: "kkkkkk", Timestamp: t0 - 1000},
				{UniqueID: "outro", Nickname: "Outro", Comment: "canta sertanejo", Timestamp: t0 - 4000, IsFollower: boolPtr(true)},
			},
			positiveAt: 1,
		},
		// 6. Pedido curto imperativo sem tag e sem '?' ("toca boate azul")
		{
			gift: GiftInput{UniqueID: "diego", Nickname: "Diego", GiftName: "Rosa", Diamonds: 1, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "diego", Nickname: "Diego", Comment: "toca boate azul", Timestamp: t0 - 3000, IsFollower: boolPtr(false)},
				{UniqueID: "diego", Nickname: "Diego", Comment: "chegou o presente?", Timestamp: t0 - 200, IsFollower: boolPtr(false)},
			},
			positiveAt: 0,
		},
		// 7. Pedido de oração sem '?' com tag "oração"
		{
			gift: GiftInput{UniqueID: "maria_fe", Nickname: "Maria", GiftName: "Coração de Mão", TargetTag: "oração", Diamonds: 100, StreakStartedAt: t0 - 10000, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "maria_fe", Nickname: "Maria", Comment: "amem", Timestamp: t0 - 40000, IsFollower: boolPtr(true)},
				{UniqueID: "maria_fe", Nickname: "Maria", Comment: "ora pela saude da minha mae por favor", Timestamp: t0 - 9000, IsFollower: boolPtr(true)},
				{UniqueID: "maria_fe", Nickname: "Maria", Comment: "enviei o coracao", Timestamp: t0 - 500, IsFollower: boolPtr(true)},
			},
			positiveAt: 1,
		},
		// 8. Pergunta enviada logo DEPOIS do presente (+3s, capturada no forward review)
		{
			gift: GiftInput{UniqueID: "lucas_sp", Nickname: "Lucas", GiftName: "Rosa", TargetTag: "pergunta", Diamonds: 1, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "lucas_sp", Nickname: "Lucas", Comment: "opa cheguei", Timestamp: t0 - 60000},
				{UniqueID: "lucas_sp", Nickname: "Lucas", Comment: "como comecar do zero?", Timestamp: t0 + 3200},
				{UniqueID: "terceiro", Nickname: "Terceiro", Comment: "qual corretora voce usa?", Timestamp: t0 - 2000},
			},
			positiveAt: 1,
		},
		// 9. Falso positivo clássico: doadora "Ana" calada, estranha "Juliana" falando -> NENHUMA bate!
		{
			gift: GiftInput{UniqueID: "ana_123", Nickname: "Ana", GiftName: "Rosa", Diamonds: 1, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "juliana_rj", Nickname: "Juliana", Comment: "qual o nome desse filme?", Timestamp: t0 - 3000, IsFollower: boolPtr(true)},
				{UniqueID: "mariana_mg", Nickname: "Mariana", Comment: "oi gente boa noite", Timestamp: t0 - 1000, IsFollower: boolPtr(true)},
			},
			positiveAt: -1,
		},
		// 10. Doador só mandou risada / emoji / saudação (mesmo sendo seguidor!) -> NENHUMA bate!
		{
			gift: GiftInput{UniqueID: "pedro1", Nickname: "Pedro", GiftName: "Rosa", Diamonds: 10, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "pedro1", Nickname: "Pedro", Comment: "kkkkkkk", Timestamp: t0 - 5000, IsFollower: boolPtr(true)},
				{UniqueID: "pedro1", Nickname: "Pedro", Comment: "🔥🔥🔥", Timestamp: t0 - 2000, IsFollower: boolPtr(true)},
				{UniqueID: "pedro1", Nickname: "Pedro", Comment: "oi", Timestamp: t0 - 500, IsFollower: boolPtr(true)},
			},
			positiveAt: -1,
		},
		// 11. Doador só mandou meta-comentário ("mandei a rosa?") sem pergunta antes -> NENHUMA bate!
		{
			gift: GiftInput{UniqueID: "bia_01", Nickname: "Bia", GiftName: "Rosa", Diamonds: 1, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "bia_01", Nickname: "Bia", Comment: "mandei a rosa? chegou?", Timestamp: t0 - 400, IsFollower: boolPtr(true)},
			},
			positiveAt: -1,
		},
		// 12. Pedido de salve / dedicatória sem '?'
		{
			gift: GiftInput{UniqueID: "bruna_k", Nickname: "Bruna", GiftName: "Boné", TargetTag: "dedicatória", Diamonds: 99, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "bruna_k", Nickname: "Bruna", Comment: "oi", Timestamp: t0 - 30000},
				{UniqueID: "bruna_k", Nickname: "Bruna", Comment: "manda salve pra campinas", Timestamp: t0 - 4000},
			},
			positiveAt: 1,
		},
		// 13. Pergunta sem '?' com estrutura interrogativa ("me tira uma duvida...")
		{
			gift: GiftInput{UniqueID: "rafa_dev", Nickname: "Rafa", GiftName: "Café", Diamonds: 1, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "rafa_dev", Nickname: "Rafa", Comment: "me tira uma duvida sobre esse audio", Timestamp: t0 - 6000, IsFollower: boolPtr(false)},
				{UniqueID: "outro2", Nickname: "Outro2", Comment: "qual microfone é esse?", Timestamp: t0 - 5000, IsFollower: boolPtr(true)},
			},
			positiveAt: 0,
		},
		// 14. Amigo envia presente mencionando @apelido inteiro na pergunta
		{
			gift: GiftInput{UniqueID: "apoiador_vip", Nickname: "ThiagoVIP", GiftName: "Confete", Diamonds: 100, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "novato", Nickname: "Novato", Comment: "thiagovip obrigado! qual o sentido de mateus 5?", Timestamp: t0 + 2000},
				{UniqueID: "outro3", Nickname: "Outro3", Comment: "boa noite", Timestamp: t0 - 2000},
			},
			positiveAt: 0,
		},
		// 15. Doador faz duas perguntas distantes: a próxima ao presente vence
		{
			gift: GiftInput{UniqueID: "camila", Nickname: "Camila", GiftName: "Perfume", Diamonds: 20, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "camila", Nickname: "Camila", Comment: "ta ouvindo bem?", Timestamp: t0 - 150000},
				{UniqueID: "camila", Nickname: "Camila", Comment: "qual conselho pra quem vai casar?", Timestamp: t0 - 3000},
			},
			positiveAt: 1,
		},
		// 16. Doador sem UID (fallback por apelido exato)
		{
			gift: GiftInput{UniqueID: "", Nickname: "Dona Florinda", GiftName: "Rosa", Diamonds: 1, SettledAt: t0},
			candidates: []CandidateInput{
				{UniqueID: "", Nickname: "Dona Florinda", Comment: "quando abre a turma?", Timestamp: t0 - 2000},
				{UniqueID: "", Nickname: "Seu Madruga", Comment: "quanto custa?", Timestamp: t0 - 1000},
			},
			positiveAt: 0,
		},
	}

	// Multiplicamos cada arquétipo variando estado de seguidor (nil, true, false)
	// e pequenos offsets temporais para evitar correlação espúria em árvores rasas.
	followerVariants := []*bool{nil, boolPtr(true), boolPtr(false)}
	offsetsMs := []int64{0, -1500, -8000}
	samples := make([]Sample, 0, len(base)*len(followerVariants)*len(offsetsMs)*3)

	for fIdx, fState := range followerVariants {
		for oIdx, offset := range offsetsMs {
			for sIdx, sc := range base {
				g := sc.gift
				cands := make([]CandidateInput, len(sc.candidates))
				for i, c := range sc.candidates {
					cMod := c
					cMod.IsFollower = fState
					cMod.Timestamp += offset
					cands[i] = cMod
				}
				vecs := ExtractGroupFeatures(g, cands)
				groupID := fmt.Sprintf("seed-f%d-o%d-s%d", fIdx, oIdx, sIdx)
				for i, v := range vecs {
					lbl := 0
					if i == sc.positiveAt {
						lbl = 1
					}
					samples = append(samples, Sample{
						GroupID:  groupID,
						Features: v,
						Label:    lbl,
						Weight:   1.0,
					})
				}
			}
		}
	}

	cfg := DefaultTrainConfig()
	cfg.Seed = 42
	cfg.Source = "rf-seed"
	f, _ := TrainForest(samples, cfg)
	seedData = samples
	seedForest = f
}
