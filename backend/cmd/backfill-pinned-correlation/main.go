// backfill-pinned-correlation converte comentários fixados ("pins") que
// parecem pergunta em amostras rotuladas para o Random Forest de correlação
// por organização (correlation_samples, source="pinned-backfill").
//
// Fixar um comentário é validação humana de que a mensagem era uma pergunta
// ou pedido real do doador — exatamente o rótulo positivo que o RF precisa.
// O pareamento pin↔presente usa target_gift_history (mesmo uniqueId) e os
// candidatos vêm de user_messages da mesma live, espelhando a ordem do
// runtime (doadores primeiro, cap 14, timestamps ascendentes).
//
// Roda local contra o banco de produção via túnel SSH (nenhum dado novo sai
// do VPS além dos vetores zero-PII gravados). A gravação é idempotente e NÃO
// apaga nada: INSERT ... ON CONFLICT DO NOTHING. Use deploy/train-correlation.sh:
//
//	./deploy/train-correlation.sh compare        # métricas das duas janelas (nada gravado)
//	./deploy/train-correlation.sh apply runtime  # grava amostras (janela runtime|wide)
package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/thiagohmm/tiktok-live-monitor/internal/correlationrf"
	"github.com/thiagohmm/tiktok-live-monitor/internal/database"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
	"github.com/thiagohmm/tiktok-live-monitor/internal/questionclassifier"
)

const (
	backfillSource = "pinned-backfill"

	// Espelho do runtime (backend/internal/monitor): janela de correlação de
	// 3 minutos, cap de 14 candidatos, doadores primeiro (cap 8).
	runtimeWindowMS  = int64(3 * time.Minute / time.Millisecond)
	runtimeAfterMS   = int64(10 * time.Second / time.Millisecond)
	maxCandidates    = 14
	maxDonorMessages = 8
	wideBeforeMS     = int64(15 * time.Minute / time.Millisecond)
	wideAfterMS      = int64(5 * time.Minute / time.Millisecond)
	diamondMatchMS   = int64(2 * time.Minute / time.Millisecond)
	orgSampleWeight  = 2.5
	seedAnchorWeight = 0.25
)

// windowSpec descreve como parear um pin com presentes-alvo e montar a
// janela de candidatos. runtime é fiel ao que o modelo vê em produção;
// wide alarga o pareamento pin↔presente (trade-off declarado no plano).
type windowSpec struct {
	name string
	// anchorLoMS/anchorHiMS: offsets relativos ao tempo real do comentário
	// (cópia em user_messages; fallback = ts do próprio pin).
	anchorLoMS, anchorHiMS int64
	// wide alarga o pareamento pin↔presente e a janela de candidatos
	// ([anchor-15min, anchor+5min]); runtime é fiel à produção.
	wide bool
}

var windows = map[string]windowSpec{
	"runtime": {name: "runtime", anchorLoMS: -runtimeWindowMS, anchorHiMS: runtimeAfterMS},
	"wide":    {name: "wide", anchorLoMS: -wideBeforeMS, anchorHiMS: wideAfterMS, wide: true},
}

func (w windowSpec) anchorRange(refMS int64) (int64, int64) {
	return refMS + w.anchorLoMS, refMS + w.anchorHiMS
}

func (w windowSpec) candidateRange(anchorMS int64) (int64, int64) {
	if w.wide {
		return anchorMS - wideBeforeMS, anchorMS + wideAfterMS
	}
	return anchorMS - runtimeWindowMS, anchorMS + runtimeAfterMS
}

type pinRow struct {
	ID         int64
	LiveName   string
	UniqueID   string
	Nickname   string
	Comment    string
	IsFollower *bool
	TsMS       int64
	OrgID      string
}

type anchorRow struct {
	LiveName   string
	UniqueID   string
	Nickname   string
	GiftName   string
	ReceivedMS int64
}

type msgRow struct {
	UniqueID string
	Username string
	Message  string
	TsMS     int64
}

type giftRow struct {
	GiftName    string
	RepeatCount int
	TsMS        int64
}

// sentinels de buildCandidates
const (
	pinIdxForaJanela = -1 // pin/cópia fora da janela de candidatos
)

// copyMatchMaxMS: o timestamp do pin (evento de fixação) e o de user_messages
// (inserção ~ envio) divergem nos dois sentidos (p50 ≈ 76 s, cauda longa);
// aceita-se cópia a até 2 h de distância como o mesmo comentário.
const copyMatchMaxMS = int64(2 * time.Hour / time.Millisecond)

func main() {
	apply := flag.Bool("apply", false, "gravar as amostras (padrão: --compare, nada é gravado)")
	window := flag.String("window", "", "janela a aplicar com --apply: runtime|wide")
	orgFilter := flag.String("org", "", "processar apenas esta organização")
	flag.Parse()

	if *apply && *window != "runtime" && *window != "wide" {
		log.Fatal("--apply exige --window runtime|wide")
	}

	if cls, err := questionclassifier.LoadEmbedded(); err != nil {
		log.Printf("aviso: classificador embarcado indisponível (features 22..25 neutras): %v", err)
	} else {
		correlationrf.SetQuestionClassifier(cls)
	}

	db, err := database.OpenFromEnv()
	if err != nil {
		log.Fatalf("abrir banco: %v", err)
	}
	defer func() { _ = db.Close() }()

	data, err := loadProductionData(db, *orgFilter)
	if err != nil {
		log.Fatalf("carregar dados: %v", err)
	}

	// Grupos por janela: org → pinID → amostras.
	built := map[string]map[string]map[int64][]model.CorrelationSample{
		"runtime": {},
		"wide":    {},
	}
	stats := map[string]map[string]int{
		"all":     {},
		"runtime": {},
		"wide":    {},
	}

	for _, pin := range data.pins {
		if !looksQuestionLike(pin.Comment) {
			stats["all"]["nao-pergunta"]++
			continue
		}
		stats["all"]["elegiveis"]++
		for _, wname := range []string{"runtime", "wide"} {
			w := windows[wname]
			samples, reason := buildGroup(pin, data, w)
			if reason != "" {
				stats[wname][reason]++
				continue
			}
			if built[wname][pin.OrgID] == nil {
				built[wname][pin.OrgID] = map[int64][]model.CorrelationSample{}
			}
			built[wname][pin.OrgID][pin.ID] = samples
			stats[wname]["grupos"]++
			stats[wname]["amostras"] += len(samples)
		}
	}

	reportStats(stats)

	if !*apply {
		compareOrgs(built)
		fmt.Println("\nmodo compare: nada gravado. Para aplicar: --apply --window <runtime|wide>")
		return
	}

	totalGroups, totalSamples := 0, 0
	for _, orgID := range sortedKeys(built[*window]) {
		groups, samples, err := insertSampleGroups(db.SQLDB(), orgID, built[*window][orgID])
		if err != nil {
			log.Printf("[backfill] org=%s FALHOU: %v", orgID, err)
			continue
		}
		totalGroups += groups
		totalSamples += samples
	}
	fmt.Printf("\nAPLICADO (janela=%s): %d grupos, %d amostras gravadas (source=%s)\n",
		*window, totalGroups, totalSamples, backfillSource)
	fmt.Println("Próximo passo: reiniciar o backend para a consolidação retreinar as orgs.")
}

// insertSampleGroups grava as amostras com INSERT idempotente
// (ON CONFLICT DO NOTHING na unique (org_id, group_id, candidate_slot)).
// Nada é apagado: reexecuções não duplicam nem substituem dados existentes.
func insertSampleGroups(sqlDB *sql.DB, orgID string, groups map[int64][]model.CorrelationSample) (int, int, error) {
	totalGroups, totalSamples := 0, 0
	for _, pinID := range sortedIntKeys(groups) {
		samples := groups[pinID]
		groupID := fmt.Sprintf("pinned-%d", pinID)
		if correlationrf.FeatureVersion > 1 {
			groupID = fmt.Sprintf("pinned-v%d-%d", correlationrf.FeatureVersion, pinID)
		}
		tx, err := sqlDB.Begin()
		if err != nil {
			return totalGroups, totalSamples, fmt.Errorf("begin tx: %w", err)
		}
		inserted := 0
		for i, s := range samples {
			rawFeat, err := json.Marshal(s.Features)
			if err != nil {
				_ = tx.Rollback()
				return totalGroups, totalSamples, fmt.Errorf("marshal features: %w", err)
			}
			res, err := tx.Exec(`
				INSERT INTO correlation_samples
					(org_id, group_id, candidate_slot, feature_version, features_json, label, source)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT (org_id, group_id, candidate_slot) DO NOTHING
			`, orgID, groupID, i, s.FeatureVersion, string(rawFeat), s.Label, s.Source)
			if err != nil {
				_ = tx.Rollback()
				return totalGroups, totalSamples, fmt.Errorf("insert sample grupo %s: %w", groupID, err)
			}
			if n, _ := res.RowsAffected(); n > 0 {
				inserted++
			}
		}
		if err := tx.Commit(); err != nil {
			return totalGroups, totalSamples, fmt.Errorf("commit grupo %s: %w", groupID, err)
		}
		if inserted > 0 {
			totalGroups++
			totalSamples += inserted
		}
	}
	return totalGroups, totalSamples, nil
}

type productionData struct {
	pins        []pinRow
	targetGifts map[string][]anchorRow // live|uid → anchors
	gifts       map[string][]giftRow   // live|uid → presentes (diamantes)
	messages    map[string][]msgRow    // live_name → mensagens ordenadas por timestamp
}

func loadProductionData(db *database.DB, orgFilter string) (*productionData, error) {
	sqlDB := db.SQLDB()
	data := &productionData{
		targetGifts: map[string][]anchorRow{},
		gifts:       map[string][]giftRow{},
		messages:    map[string][]msgRow{},
	}

	rows, err := sqlDB.Query(`
		SELECT p.id, p.live_name, p."uniqueId", p.nickname, p.comment, p.is_follower,
		       (EXTRACT(EPOCH FROM p.timestamp) * 1000)::bigint, COALESCE(ls.org_id, '')
		FROM pinned_comments p
		LEFT JOIN live_sessions ls ON ls.id = p.live_id
		ORDER BY p.id
	`)
	if err != nil {
		return nil, fmt.Errorf("consultar pinned_comments: %w", err)
	}
	for rows.Next() {
		var (
			p          pinRow
			isFollower interface{}
		)
		if err := rows.Scan(&p.ID, &p.LiveName, &p.UniqueID, &p.Nickname, &p.Comment,
			&isFollower, &p.TsMS, &p.OrgID); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan pin: %w", err)
		}
		if isFollower != nil {
			switch v := isFollower.(type) {
			case int64:
				b := v != 0
				p.IsFollower = &b
			case int32:
				b := v != 0
				p.IsFollower = &b
			}
		}
		if orgFilter != "" && p.OrgID != orgFilter {
			continue
		}
		if p.OrgID == "" {
			continue // sem organização resolvida: a amostra não tem escopo de tenant
		}
		data.pins = append(data.pins, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar pinned_comments: %w", err)
	}

	rows, err = sqlDB.Query(`
		SELECT live_name, "uniqueId", nickname, gift_name,
		       (EXTRACT(EPOCH FROM received_at) * 1000)::bigint
		FROM target_gift_history
		ORDER BY received_at
	`)
	if err != nil {
		return nil, fmt.Errorf("consultar target_gift_history: %w", err)
	}
	for rows.Next() {
		var a anchorRow
		if err := rows.Scan(&a.LiveName, &a.UniqueID, &a.Nickname, &a.GiftName, &a.ReceivedMS); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan target gift: %w", err)
		}
		key := a.LiveName + "|" + normalizeKey(a.UniqueID)
		data.targetGifts[key] = append(data.targetGifts[key], a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar target_gift_history: %w", err)
	}

	rows, err = sqlDB.Query(`
		SELECT live_name, "uniqueId", gift_name, repeat_count,
		       (EXTRACT(EPOCH FROM timestamp) * 1000)::bigint
		FROM gifts
		ORDER BY timestamp
	`)
	if err != nil {
		return nil, fmt.Errorf("consultar gifts: %w", err)
	}
	for rows.Next() {
		var (
			liveName, uid string
			g             giftRow
		)
		if err := rows.Scan(&liveName, &uid, &g.GiftName, &g.RepeatCount, &g.TsMS); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan gift: %w", err)
		}
		key := liveName + "|" + normalizeKey(uid)
		data.gifts[key] = append(data.gifts[key], g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar gifts: %w", err)
	}

	rows, err = sqlDB.Query(`
		SELECT live_name, "uniqueId", username, message,
		       (EXTRACT(EPOCH FROM timestamp) * 1000)::bigint
		FROM user_messages
		ORDER BY live_name, timestamp
	`)
	if err != nil {
		return nil, fmt.Errorf("consultar user_messages: %w", err)
	}
	for rows.Next() {
		var (
			m msgRow
			liveName string
		)
		if err := rows.Scan(&liveName, &m.UniqueID, &m.Username, &m.Message, &m.TsMS); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan message: %w", err)
		}
		data.messages[liveName] = append(data.messages[liveName], m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar user_messages: %w", err)
	}

	return data, nil
}

// buildGroup monta as amostras de um pin: o tempo real do comentário é a cópia
// em user_messages (uid+texto; fallback = ts do próprio pin); a âncora é o
// presente-alvo mais próximo desse tempo; candidatos = user_messages da janela
// espelhando a ordem do runtime; a cópia do pin é o candidato rotulado 1.
func buildGroup(pin pinRow, data *productionData, w windowSpec) ([]model.CorrelationSample, string) {
	key := pin.LiveName + "|" + normalizeKey(pin.UniqueID)
	msgs := data.messages[pin.LiveName]

	// Tempo real do comentário: cópia em user_messages (a até 2 h do ts do
	// pin); sem cópia, o próprio ts do pin (melhor sinal disponível).
	ref := pin.TsMS
	hasCopy := false
	if copy, found := findBestCopy(pin, msgs); found {
		ref = copy.TsMS
		hasCopy = true
	}

	lo, hi := w.anchorRange(ref)
	var best *anchorRow
	for i := range data.targetGifts[key] {
		a := &data.targetGifts[key][i]
		if a.ReceivedMS < lo || a.ReceivedMS > hi {
			continue
		}
		if best == nil || abs64(a.ReceivedMS-ref) < abs64(best.ReceivedMS-ref) {
			best = a
		}
	}
	if best == nil {
		return nil, "sem-presente-alvo"
	}

	// Diamantes via gifts do mesmo doador em ±2 min do received_at; sem match, pula.
	diamonds, found := 0, false
	for _, g := range data.gifts[key] {
		if abs64(g.TsMS-best.ReceivedMS) <= diamondMatchMS {
			diamonds = g.RepeatCount
			found = true
		}
	}
	if !found {
		return nil, "sem-diamantes"
	}

	candLo, candHi := w.candidateRange(best.ReceivedMS)
	candidates, pinIdx := buildCandidates(msgs, pin, ref, candLo, candHi, hasCopy)
	if pinIdx == pinIdxForaJanela {
		return nil, "pin-fora-da-janela"
	}

	gift := correlationrf.GiftInput{
		UniqueID:  best.UniqueID,
		Nickname:  best.Nickname,
		GiftName:  best.GiftName,
		Diamonds:  diamonds,
		SettledAt: best.ReceivedMS,
	}
	vectors := correlationrf.ExtractGroupFeatures(gift, candidates)
	if len(vectors) == 0 {
		return nil, "sem-features"
	}

	groupID := fmt.Sprintf("pinned-%d", pin.ID)
	samples := make([]model.CorrelationSample, 0, len(vectors))
	for i, vec := range vectors {
		features := vec[:]
		label := 0
		if i == pinIdx {
			label = 1
		}
		samples = append(samples, model.CorrelationSample{
			OrgID:          pin.OrgID,
			GroupID:        groupID,
			CandidateSlot:  i,
			FeatureVersion: correlationrf.FeatureVersion,
			Features:       features,
			Label:          label,
			Source:         backfillSource,
		})
	}
	return samples, ""
}

// buildCandidates replica collectGiftCandidates do runtime: dedupe por
// (uid|comentário|ts), doadores primeiro (cap 8, mais recentes), demais até
// 14 no total, tudo ordenado por timestamp ascendente. O positivo é a cópia do
// pin (uid+texto folded): com cópia no log, busca-se a mais próxima do tempo
// real do comentário entre os candidatos; sem cópia, o pin entra como
// candidato próprio se a janela permitir. pinIdx == pinIdxForaJanela = pulo.
func buildCandidates(msgs []msgRow, pin pinRow, ref int64, lo, hi int64, hasCopy bool) ([]correlationrf.CandidateInput, int) {
	pinUID := normalizeKey(pin.UniqueID)
	pinNick := foldKey(pin.Nickname)
	pinFold := foldKey(pin.Comment)

	seen := map[string]bool{}
	donor := make([]correlationrf.CandidateInput, 0, 8)
	others := make([]correlationrf.CandidateInput, 0, 16)

	for _, m := range msgs {
		if m.TsMS < lo || m.TsMS > hi {
			continue
		}
		k := normalizeKey(m.UniqueID) + "|" + foldKey(m.Message) + "|" + fmt.Sprintf("%d", m.TsMS)
		if seen[k] {
			continue
		}
		seen[k] = true
		c := correlationrf.CandidateInput{
			UniqueID: m.UniqueID, Nickname: m.Username, Comment: m.Message,
			Timestamp: m.TsMS, IsFollower: nil,
		}
		isDonor := (pinUID != "" && normalizeKey(m.UniqueID) == pinUID) ||
			(pinNick != "" && foldKey(m.Username) == pinNick)
		if isDonor {
			donor = append(donor, c)
		} else {
			others = append(others, c)
		}
	}

	sort.SliceStable(donor, func(i, j int) bool { return donor[i].Timestamp < donor[j].Timestamp })
	sort.SliceStable(others, func(i, j int) bool { return others[i].Timestamp < others[j].Timestamp })
	if len(donor) > maxDonorMessages {
		donor = donor[len(donor)-maxDonorMessages:]
	}
	rem := maxCandidates - len(donor)
	if rem < 0 {
		rem = 0
	}
	if len(others) > rem {
		others = others[len(others)-rem:]
	}

	combined := append(append([]correlationrf.CandidateInput{}, donor...), others...)
	sort.SliceStable(combined, func(i, j int) bool { return combined[i].Timestamp < combined[j].Timestamp })

	if hasCopy {
		// Positivo = cópia do pin presente nos candidatos (mais próxima do tempo
		// real do comentário). Se a janela/cap a eliminou, o grupo é pulado.
		bestIdx, bestDiff := -1, int64(-1)
		for i, c := range combined {
			if normalizeKey(c.UniqueID) != pinUID || foldKey(c.Comment) != pinFold {
				continue
			}
			diff := abs64(c.Timestamp - ref)
			if bestIdx < 0 || diff < bestDiff {
				bestIdx, bestDiff = i, diff
			}
		}
		if bestIdx >= 0 {
			if pin.IsFollower != nil {
				combined[bestIdx].IsFollower = pin.IsFollower // funde o status de seguidor do pin
			}
			return combined, bestIdx
		}
		return nil, pinIdxForaJanela
	}

	// Sem cópia no log de chat: o pin entra como candidato próprio se a janela permitir.
	if pin.TsMS >= lo && pin.TsMS <= hi {
		combined = append(combined, correlationrf.CandidateInput{
			UniqueID: pin.UniqueID, Nickname: pin.Nickname, Comment: pin.Comment,
			Timestamp: pin.TsMS, IsFollower: pin.IsFollower,
		})
		sort.SliceStable(combined, func(i, j int) bool { return combined[i].Timestamp < combined[j].Timestamp })
		for i, c := range combined {
			if normalizeKey(c.UniqueID) == pinUID && foldKey(c.Comment) == pinFold {
				return combined, i
			}
		}
	}
	return nil, pinIdxForaJanela
}

// findBestCopy procura em user_messages a cópia do comentário fixado (mesmo
// uid + texto folded, a até copyMatchMaxMS do ts do pin; a mais próxima vence).
func findBestCopy(pin pinRow, msgs []msgRow) (msgRow, bool) {
	pinUID := normalizeKey(pin.UniqueID)
	pinFold := foldKey(pin.Comment)
	var best msgRow
	found := false
	bestDiff := int64(-1)
	for _, m := range msgs {
		if normalizeKey(m.UniqueID) != pinUID || foldKey(m.Message) != pinFold {
			continue
		}
		diff := abs64(m.TsMS - pin.TsMS)
		if diff > copyMatchMaxMS {
			continue
		}
		if !found || diff < bestDiff {
			best, found, bestDiff = m, true, diff
		}
	}
	return best, found
}

// looksQuestionLike approxima o filtro SQL usado na investigação (substring
// interrogativa ou "?") sobre o texto sem acentos/minúsculas.
func looksQuestionLike(comment string) bool {
	raw := strings.TrimSpace(comment)
	if raw == "" {
		return false
	}
	if strings.ContainsAny(raw, "?¿") {
		return true
	}
	f := " " + foldKey(raw)
	for _, cue := range []string{
		"pq ", " pk ", " por que", " porque", " como", " quando", " onde", " aonde",
		" quem", " qual", " quais", " quanto", " quantos", " quantas", " sera", " duvida",
		"me diz", "me fala", "alguem sabe", "algm sabe", "tem como", "da pra", "significa",
	} {
		if strings.Contains(f, cue) {
			return true
		}
	}
	return false
}

func normalizeKey(s string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "@")
}

func foldKey(s string) string {
	replacer := strings.NewReplacer(
		"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
		"é", "e", "è", "e", "ê", "e", "ë", "e",
		"í", "i", "ì", "i", "î", "i", "ï", "i",
		"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
		"ú", "u", "ù", "u", "û", "u", "ü", "u",
		"ç", "c", "ñ", "n",
	)
	return strings.Join(strings.Fields(replacer.Replace(strings.ToLower(strings.TrimSpace(s)))), " ")
}

// compareOrgs treina (em memória) o RF de cada org nas duas janelas e imprime
// as métricas de validação — o gate de promoção real continua sendo o do
// controller no servidor.
func compareOrgs(built map[string]map[string]map[int64][]model.CorrelationSample) {
	seeds := correlationrf.SeedSamples()
	for i := range seeds {
		seeds[i].Weight = seedAnchorWeight
	}
	for _, orgID := range sortedKeys2(built["runtime"], built["wide"]) {
		fmt.Printf("\norg=%s\n", orgID)
		for _, wname := range []string{"runtime", "wide"} {
			groups := built[wname][orgID]
			if len(groups) == 0 {
				fmt.Printf("  %-8s: sem grupos\n", wname)
				continue
			}
			orgSamples := toRFSamples(flattenSamples(groups))
			trainSet := append(append([]correlationrf.Sample{}, seeds...), orgSamples...)
			cfg := correlationrf.DefaultTrainConfig()
			cfg.Source = "rf-backfill-" + wname
			candidate, _ := correlationrf.TrainForest(trainSet, cfg)
			candEval := correlationrf.EvaluateForest(candidate, orgSamples)
			seedEval := correlationrf.EvaluateForest(correlationrf.DefaultSeedForest(), orgSamples)
			fmt.Printf("  %-8s: %d grupos, %d amostras | candidato top1=%.3f brier=%.3f | seed top1=%.3f\n",
				wname, len(groups), len(orgSamples), candEval.Top1Accuracy, candEval.BrierScore, seedEval.Top1Accuracy)
		}
	}
}

func flattenSamples(groups map[int64][]model.CorrelationSample) []model.CorrelationSample {
	out := make([]model.CorrelationSample, 0)
	for _, pinID := range sortedIntKeys(groups) {
		out = append(out, groups[pinID]...)
	}
	return out
}

func toRFSamples(samples []model.CorrelationSample) []correlationrf.Sample {
	out := make([]correlationrf.Sample, 0, len(samples))
	for _, s := range samples {
		if len(s.Features) != correlationrf.NumFeatures {
			continue
		}
		var vec [correlationrf.NumFeatures]float64
		copy(vec[:], s.Features)
		out = append(out, correlationrf.Sample{
			GroupID: s.GroupID, Features: vec, Label: s.Label, Weight: orgSampleWeight,
		})
	}
	return out
}

func reportStats(stats map[string]map[string]int) {
	for _, wname := range []string{"all", "runtime", "wide"} {
		fmt.Printf("\n== %s ==\n", wname)
		for _, k := range sortedStatKeys(stats[wname]) {
			fmt.Printf("  %-20s %d\n", k, stats[wname][k])
		}
	}
}

func sortedKeys(m map[string]map[int64][]model.CorrelationSample) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedKeys2(maps ...map[string]map[int64][]model.CorrelationSample) []string {
	set := map[string]bool{}
	for _, m := range maps {
		for k := range m {
			set[k] = true
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedIntKeys(m map[int64][]model.CorrelationSample) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func sortedStatKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}