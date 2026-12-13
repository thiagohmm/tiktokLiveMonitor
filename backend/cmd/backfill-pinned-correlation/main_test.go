package main

import (
	"testing"

	"github.com/thiagohmm/tiktok-live-monitor/internal/correlationrf"
)

func boolPtr(b bool) *bool { return &b }

func TestLooksQuestionLike(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"queria saber se estou grávida?", true},
		{"pq parou tanto tempo", true},
		{"Como vc faz tal edição", true},
		{"alguem sabe o nome da musica", true},
		{"PARA PARTICIPAR: SEGUIR + CURTIR + COMPARTILHAR", false},
		{"manda salve pra fulana", false},
		{"kkkkkk", false},
		{"", false},
	}
	for _, c := range cases {
		if got := looksQuestionLike(c.text); got != c.want {
			t.Errorf("looksQuestionLike(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func fixtureData() *productionData {
	return &productionData{
		targetGifts: map[string][]anchorRow{
			"live1|donor1": {
				{LiveName: "live1", UniqueID: "donor1", Nickname: "Dom", GiftName: "Rosa", ReceivedMS: 950000},
				{LiveName: "live1", UniqueID: "donor1", Nickname: "Dom", GiftName: "Rosas", ReceivedMS: 990000},
			},
		},
		gifts: map[string][]giftRow{
			"live1|donor1": {
				{GiftName: "Rosa", RepeatCount: 1, TsMS: 950000},
				{GiftName: "Rosas", RepeatCount: 5, TsMS: 990000},
			},
		},
		messages: map[string][]msgRow{
			"live1": {
				{UniqueID: "donor1", Username: "Dom", Message: "qual a musica?", TsMS: 995000},
				{UniqueID: "other1", Username: "Out", Message: "boa noite", TsMS: 996000},
				{UniqueID: "other2", Username: "Out2", Message: "primeira vez aqui", TsMS: 997000},
				{UniqueID: "donor1", Username: "Dom", Message: "oi", TsMS: 998000},
				{UniqueID: "other1", Username: "Out", Message: "qual a musica?", TsMS: 999000},
			},
		},
	}
}

func TestBuildGroupRuntime(t *testing.T) {
	d := fixtureData()
	pin := pinRow{
		ID: 1, LiveName: "live1", UniqueID: "donor1", Nickname: "Dom",
		Comment: "qual a musica?", TsMS: 1000000, OrgID: "org1", IsFollower: boolPtr(true),
	}
	samples, reason := buildGroup(pin, d, windows["runtime"])
	if reason != "" {
		t.Fatalf("esperava grupo, got reason=%q", reason)
	}
	// Cópia em 995000 → ref=995000; âncora mais próxima: Rosas em 990000;
	// janela de candidatos [810000, 1000000] → todas as 5 mensagens cabem.
	if len(samples) != 5 {
		t.Fatalf("esperava 5 amostras, got %d", len(samples))
	}
	positives := 0
	for i, s := range samples {
		if s.GroupID != "pinned-1" {
			t.Errorf("amostra %d: group_id=%q", i, s.GroupID)
		}
		if s.OrgID != "org1" {
			t.Errorf("amostra %d: org_id=%q", i, s.OrgID)
		}
		if s.FeatureVersion != correlationrf.FeatureVersion {
			t.Errorf("amostra %d: feature_version=%d", i, s.FeatureVersion)
		}
		if len(s.Features) != correlationrf.NumFeatures {
			t.Errorf("amostra %d: %d features", i, len(s.Features))
		}
		if s.Source != backfillSource {
			t.Errorf("amostra %d: source=%q", i, s.Source)
		}
		if s.Label == 1 {
			positives++
			f := s.Features
			if f[0] != 1 { // same_uid
				t.Errorf("positivo sem same_uid: %v", f[:4])
			}
			if f[10] < 1 { // has_question_mark
				t.Errorf("positivo sem interrogação: %v", f[10])
			}
			if f[3] != 1 { // is_follower fundido do pin
				t.Errorf("positivo sem is_follower fundido")
			}
		}
	}
	if positives != 1 {
		t.Fatalf("esperava exatamente 1 positivo, got %d", positives)
	}
}

func TestBuildGroupSkips(t *testing.T) {
	pin := pinRow{ID: 2, LiveName: "live1", UniqueID: "donor1", Nickname: "Dom",
		Comment: "qual a musica?", TsMS: 1000000, OrgID: "org1"}

	// Sem presente-alvo na janela.
	dNoAnchor := fixtureData()
	dNoAnchor.targetGifts = map[string][]anchorRow{}
	if _, reason := buildGroup(pin, dNoAnchor, windows["runtime"]); reason != "sem-presente-alvo" {
		t.Errorf("esperava sem-presente-alvo, got %q", reason)
	}

	// Presente-alvo sem registro de diamantes.
	dNoGifts := fixtureData()
	dNoGifts.gifts = map[string][]giftRow{}
	if _, reason := buildGroup(pin, dNoGifts, windows["runtime"]); reason != "sem-diamantes" {
		t.Errorf("esperava sem-diamantes, got %q", reason)
	}

	// Cópia do pin fora da janela de candidatos: âncora bem antes do comentário.
	// ref=995000; âncora única em 820000 (dentro de [815000, 1005000]);
	// janela runtime [640000, 830000] não contém a cópia em 995000.
	dFar := &productionData{
		targetGifts: map[string][]anchorRow{
			"live1|donor1": {{LiveName: "live1", UniqueID: "donor1", Nickname: "Dom", GiftName: "Rosa", ReceivedMS: 820000}},
		},
		gifts: map[string][]giftRow{
			"live1|donor1": {{GiftName: "Rosa", RepeatCount: 3, TsMS: 820000}},
		},
		messages: map[string][]msgRow{
			"live1": {{UniqueID: "donor1", Username: "Dom", Message: "qual a musica?", TsMS: 995000}},
		},
	}
	if _, reason := buildGroup(pin, dFar, windows["runtime"]); reason != "pin-fora-da-janela" {
		t.Errorf("esperava pin-fora-da-janela (runtime), got %q", reason)
	}
	// A janela wide ([anchor-15min, anchor+5min] = [-80000, 1120000]) salva o grupo.
	if _, reason := buildGroup(pin, dFar, windows["wide"]); reason != "" {
		t.Errorf("esperava grupo na janela wide, got %q", reason)
	}
}

func TestBuildCandidatesCapsAndOrder(t *testing.T) {
	// 10 mensagens do doador + 10 de outros: cap 8 doadores + 6 outros = 14,
	// ordenadas por timestamp ascendente.
	var msgs []msgRow
	base := int64(1000000)
	for i := 0; i < 10; i++ {
		msgs = append(msgs, msgRow{UniqueID: "donor1", Username: "Dom",
			Message: "msg doador", TsMS: base + int64(i)*1000})
	}
	for i := 0; i < 10; i++ {
		msgs = append(msgs, msgRow{UniqueID: "other", Username: "Out",
			Message: "msg outro", TsMS: base + int64(i)*1000 + 500})
	}
	pin := pinRow{UniqueID: "donor1", Nickname: "Dom", Comment: "msg doador", TsMS: base + 9000}
	cands, pinIdx := buildCandidates(msgs, pin, base+9000, base-10000, base+20000, true)
	if len(cands) != maxCandidates {
		t.Fatalf("esperava %d candidatos, got %d", maxCandidates, len(cands))
	}
	for i := 1; i < len(cands); i++ {
		if cands[i].Timestamp < cands[i-1].Timestamp {
			t.Fatalf("candidatos fora de ordem em %d", i)
		}
	}
	if pinIdx < 0 {
		t.Fatal("pin não encontrado nos candidatos")
	}
	donorCount := 0
	for _, c := range cands {
		if c.UniqueID == "donor1" {
			donorCount++
		}
	}
	if donorCount != maxDonorMessages {
		t.Fatalf("esperava %d doadores, got %d", maxDonorMessages, donorCount)
	}
}

func TestBuildCandidatesPinSemCopia(t *testing.T) {
	base := int64(1000000)
	msgs := []msgRow{
		{UniqueID: "donor1", Username: "Dom", Message: "oi", TsMS: base},
		{UniqueID: "other1", Username: "Out", Message: "boa noite", TsMS: base + 1000},
	}
	// Pin sem cópia no log: entra como candidato próprio dentro da janela.
	pin := pinRow{UniqueID: "donor2", Nickname: "Fã", Comment: "qual a musica?",
		TsMS: base + 2000, IsFollower: boolPtr(true)}
	cands, pinIdx := buildCandidates(msgs, pin, base+2000, base-1000, base+10000, false)
	if pinIdx < 0 {
		t.Fatalf("esperava pin adicionado, got %d", pinIdx)
	}
	if len(cands) != 3 {
		t.Fatalf("esperava 3 candidatos, got %d", len(cands))
	}
	if cands[pinIdx].IsFollower == nil || !*cands[pinIdx].IsFollower {
		t.Error("esperava is_follower do pin no candidato adicionado")
	}

	// Pin fora da janela: pulo.
	_, pinIdx = buildCandidates(msgs, pin, base+2000, base-10000, base-5000, false)
	if pinIdx != pinIdxForaJanela {
		t.Fatalf("esperava pinIdxForaJanela (%d), got %d", pinIdxForaJanela, pinIdx)
	}
}

func TestBuildCandidatesDedup(t *testing.T) {
	base := int64(1000000)
	msgs := []msgRow{
		{UniqueID: "donor1", Username: "Dom", Message: "qual a musica?", TsMS: base},
		{UniqueID: "donor1", Username: "Dom", Message: "qual a musica?", TsMS: base}, // duplicata exata
	}
	pin := pinRow{UniqueID: "donor1", Nickname: "Dom", Comment: "qual a musica?", TsMS: base, IsFollower: boolPtr(true)}
	cands, pinIdx := buildCandidates(msgs, pin, base, base-1000, base+1000, true)
	if len(cands) != 1 {
		t.Fatalf("esperava 1 candidato (dedup), got %d", len(cands))
	}
	if pinIdx != 0 {
		t.Fatalf("esperava pinIdx 0, got %d", pinIdx)
	}
	if cands[0].IsFollower == nil || !*cands[0].IsFollower {
		t.Error("esperava is_follower fundido do pin")
	}
}

func TestFindBestCopy(t *testing.T) {
	base := int64(1000000)
	msgs := []msgRow{
		{UniqueID: "donor1", Username: "Dom", Message: "Qual a Música?", TsMS: base - 30000},
		{UniqueID: "donor1", Username: "Dom", Message: "qual a musica?", TsMS: base + 20000},
		{UniqueID: "other", Username: "Out", Message: "qual a musica?", TsMS: base},
	}
	pin := pinRow{UniqueID: "donor1", Nickname: "Dom", Comment: "qual a musica?", TsMS: base}
	best, found := findBestCopy(pin, msgs)
	if !found {
		t.Fatal("esperava cópia encontrada")
	}
	// Mais próxima do ts do pin (20 s vs 30 s) e mesmo uid.
	if best.TsMS != base+20000 {
		t.Fatalf("esperava cópia em %d, got %d", base+20000, best.TsMS)
	}

	// Cópia além de copyMatchMaxMS: não conta.
	far := pinRow{UniqueID: "donor1", Nickname: "Dom", Comment: "qual a musica?", TsMS: base + 3*60*60*1000}
	if _, found := findBestCopy(far, msgs); found {
		t.Fatal("esperava nenhuma cópia a 3 h de distância")
	}
}