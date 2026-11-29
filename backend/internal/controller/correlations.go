package controller

import (
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"

	"github.com/thiagohmm/tiktok-live-monitor/internal/correlationrf"
	"github.com/thiagohmm/tiktok-live-monitor/internal/model"
)

const (
	// retrainEveryGroups triggers an automatic background Random Forest retrain
	// during an active live every N newly labeled gift groups.
	retrainEveryGroups = 5
	// seedAnchorWeight blends canonical PT-BR scenarios at low weight so early
	// organization retrains adapt smoothly without catastrophic forgetting.
	seedAnchorWeight = 0.25
	// orgSampleWeight prioritizes the organization's real operator feedback.
	orgSampleWeight = 2.5
)

type correlationModelState struct {
	mu        sync.Mutex
	retrainMu sync.Mutex
	hydrated  map[string]bool
	forests   map[string]*correlationrf.Forest
	records   map[string]model.CorrelationModelRecord
}

// FeatureImportanceItem reports one top feature of the active Random Forest.
type FeatureImportanceItem struct {
	Name       string  `json:"name"`
	Importance float64 `json:"importance"`
}

// CorrelationModelStatus describes the active correlation model of an organization.
type CorrelationModelStatus struct {
	ActiveSource   string                  `json:"activeSource"` // "seed" | "trained"
	FeatureVersion int                     `json:"featureVersion"`
	SampleCount    int                     `json:"sampleCount"`
	GroupCount     int                     `json:"groupCount"`
	TrainedGroups  int                     `json:"trainedGroups"`
	Top1Accuracy   float64                 `json:"top1Accuracy"`
	UpdatedAt      string                  `json:"updatedAt,omitempty"`
	TopFeatures    []FeatureImportanceItem `json:"topFeatures,omitempty"`
}

// CorrelationFeedbackResult is returned after recording explicit operator feedback.
type CorrelationFeedbackResult struct {
	CorrelationID string `json:"correlationId"`
	Live          string `json:"live"`
	Action        string `json:"action"`
	SelectedSlot  int    `json:"selectedSlot"`
	Question      string `json:"question,omitempty"`
	GiftUserID    string `json:"giftUserId,omitempty"`
	GiftName      string `json:"giftName,omitempty"`
	TotalGroups   int    `json:"totalGroups"`
	Retrained     bool   `json:"retrained"`
}

func newCorrelationModelState() correlationModelState {
	return correlationModelState{
		hydrated: make(map[string]bool),
		forests:  make(map[string]*correlationrf.Forest),
		records:  make(map[string]model.CorrelationModelRecord),
	}
}

func (c *AppController) correlationRepo() (model.CorrelationRepository, bool) {
	if c == nil || c.repo == nil {
		return nil, false
	}
	store, ok := c.repo.(model.CorrelationRepository)
	return store, ok
}

// EnsureOrgCorrelationModel loads the organization's persisted Random Forest from
// PostgreSQL (if not yet hydrated in memory), consolidates any pending samples
// recorded before a restart/disconnect, and binds the forest to MonitorManager so
// both current and future lives use it immediately.
func (c *AppController) EnsureOrgCorrelationModel(orgID string) *correlationrf.Forest {
	orgID = strings.TrimSpace(orgID)
	if orgID == "" {
		return correlationrf.DefaultSeedForest()
	}

	c.corr.mu.Lock()
	alreadyHydrated := c.corr.hydrated[orgID]
	c.corr.mu.Unlock()
	if alreadyHydrated {
		// Garante consolidação síncrona de feedbacks recentes mesmo entre duas lives
		// seguidas sem restart do servidor (ex.: 1 a 4 feedbacks antes de desconectar).
		c.ConsolidateOrgCorrelationModelIfNeeded(orgID, false)
		c.corr.mu.Lock()
		f := c.corr.forests[orgID]
		c.corr.mu.Unlock()
		if f != nil {
			return f
		}
		return correlationrf.DefaultSeedForest()
	}

	store, ok := c.correlationRepo()
	if !ok {
		c.corr.mu.Lock()
		c.corr.hydrated[orgID] = true
		c.corr.mu.Unlock()
		return correlationrf.DefaultSeedForest()
	}

	var loaded *correlationrf.Forest
	var recCopy model.CorrelationModelRecord
	hasRecord := false

	rec, err := store.GetCorrelationModel(orgID, correlationrf.FeatureVersion)
	if err != nil {
		log.Printf("[CorrelationRF] load model for org %s: %v", orgID, err)
	} else if rec != nil && rec.ModelJSON != "" {
		parsed, perr := correlationrf.ParseForestJSON(rec.ModelJSON)
		if perr != nil {
			log.Printf("[CorrelationRF] ignore incompatible model for org %s: %v", orgID, perr)
		} else {
			loaded = parsed
			recCopy = *rec
			hasRecord = true
		}
	}

	c.corr.mu.Lock()
	c.corr.hydrated[orgID] = true
	if loaded != nil {
		c.corr.forests[orgID] = loaded
		c.corr.records[orgID] = recCopy
	}
	c.corr.mu.Unlock()

	if loaded != nil && c.monitorManager != nil {
		c.monitorManager.SetOrgCorrelationForest(orgID, loaded)
	}

	// If accumulated samples exist beyond what the saved model trained on (e.g.
	// feedbacks at the end of a previous live or after a FeatureVersion upgrade),
	// consolidate now so this new live starts fully up-to-date.
	if groupCount, gerr := store.CountCorrelationGroups(orgID, correlationrf.FeatureVersion); gerr == nil {
		if groupCount > 0 && (!hasRecord || groupCount > recCopy.GroupCount) {
			if _, rerr := c.RetrainOrgCorrelationModel(orgID); rerr != nil {
				log.Printf("[CorrelationRF] boot consolidation for org %s: %v", orgID, rerr)
			}
		}
	}

	c.corr.mu.Lock()
	final := c.corr.forests[orgID]
	c.corr.mu.Unlock()
	if final != nil {
		return final
	}
	return correlationrf.DefaultSeedForest()
}

// ConsolidateOrgCorrelationModelIfNeeded retrains the organization's model when
// a live disconnects if there are newly stored feedback groups not yet baked into
// correlation_models.
func (c *AppController) ConsolidateOrgCorrelationModelIfNeeded(orgID string, async bool) {
	orgID = strings.TrimSpace(orgID)
	store, ok := c.correlationRepo()
	if orgID == "" || !ok {
		return
	}
	groupCount, err := store.CountCorrelationGroups(orgID, correlationrf.FeatureVersion)
	if err != nil || groupCount == 0 {
		return
	}
	c.corr.mu.Lock()
	trainedGroups := c.corr.records[orgID].GroupCount
	c.corr.mu.Unlock()
	if groupCount <= trainedGroups {
		return
	}
	if async {
		go func() {
			if _, err := c.RetrainOrgCorrelationModel(orgID); err != nil {
				log.Printf("[CorrelationRF] disconnect consolidation for org %s: %v", orgID, err)
			}
		}()
		return
	}
	if _, err := c.RetrainOrgCorrelationModel(orgID); err != nil {
		log.Printf("[CorrelationRF] sync consolidation for org %s: %v", orgID, err)
	}
}

// SubmitCorrelationFeedback commits zero-PII training vectors to PostgreSQL and
// triggers incremental Random Forest retraining when enough new groups accumulate.
func (c *AppController) SubmitCorrelationFeedback(orgID, live, correlationID, action string, selectedSlot int) (CorrelationFeedbackResult, error) {
	orgID = strings.TrimSpace(orgID)
	if orgID == "" {
		return CorrelationFeedbackResult{}, model.ErrOrgRequired
	}
	c.EnsureOrgCorrelationModel(orgID)

	outcome, resolvedLive, err := c.monitorManager.BuildCorrelationFeedback(orgID, live, correlationID, action, selectedSlot)
	if err != nil {
		return CorrelationFeedbackResult{}, err
	}

	totalGroups := 0
	retrained := false
	if store, ok := c.correlationRepo(); ok {
		n, err := store.SaveCorrelationFeedbackBatch(orgID, outcome.GroupID, outcome.Action, outcome.Samples)
		if err != nil {
			return CorrelationFeedbackResult{}, fmt.Errorf("persist correlation feedback: %w", err)
		}
		totalGroups = n

		c.corr.mu.Lock()
		trainedGroups := c.corr.records[orgID].GroupCount
		c.corr.mu.Unlock()

		if (trainedGroups == 0 && totalGroups >= 2) || (totalGroups-trainedGroups >= retrainEveryGroups) {
			go func() {
				if _, rerr := c.RetrainOrgCorrelationModel(orgID); rerr != nil {
					log.Printf("[CorrelationRF] background retrain for org %s: %v", orgID, rerr)
				}
			}()
			retrained = true
		}
	}

	return CorrelationFeedbackResult{
		CorrelationID: outcome.CorrelationID,
		Live:          resolvedLive,
		Action:        outcome.Action,
		SelectedSlot:  outcome.SelectedSlot,
		Question:      outcome.Question,
		GiftUserID:    outcome.GiftUserID,
		GiftName:      outcome.GiftName,
		TotalGroups:   totalGroups,
		Retrained:     retrained,
	}, nil
}

// RetrainOrgCorrelationModel trains a new Random Forest over ALL historical
// samples stored for orgID (blended with low-weight seed anchors), promotes it
// if validation passes, persists it to PostgreSQL, and hot-swaps active monitors.
func (c *AppController) RetrainOrgCorrelationModel(orgID string) (bool, error) {
	orgID = strings.TrimSpace(orgID)
	if orgID == "" {
		return false, model.ErrOrgRequired
	}
	store, ok := c.correlationRepo()
	if !ok {
		return false, nil
	}

	// Serialize retraining so concurrent consolidation / shutdown calls wait for
	// any in-flight background retrain instead of returning false prematurely.
	c.corr.retrainMu.Lock()
	defer c.corr.retrainMu.Unlock()

	stored, err := store.ListCorrelationSamples(orgID, correlationrf.FeatureVersion, 15000)
	if err != nil {
		return false, err
	}
	if len(stored) == 0 {
		return false, nil
	}

	orgSamples := make([]correlationrf.Sample, 0, len(stored))
	groupSeen := make(map[string]bool)
	for _, s := range stored {
		if len(s.Features) != correlationrf.NumFeatures {
			continue
		}
		var vec [correlationrf.NumFeatures]float64
		copy(vec[:], s.Features)
		gid := "org|" + s.GroupID
		groupSeen[gid] = true
		orgSamples = append(orgSamples, correlationrf.Sample{
			GroupID:  gid,
			Features: vec,
			Label:    s.Label,
			Weight:   orgSampleWeight,
		})
	}
	realGroupCount := len(groupSeen)
	if realGroupCount == 0 {
		return false, nil
	}

	anchors := correlationrf.SeedSamples()
	for i := range anchors {
		anchors[i].Weight = seedAnchorWeight
	}
	trainSet := make([]correlationrf.Sample, 0, len(anchors)+len(orgSamples))
	trainSet = append(trainSet, anchors...)
	trainSet = append(trainSet, orgSamples...)

	cfg := correlationrf.DefaultTrainConfig()
	cfg.Source = "rf-org"
	candidate, oobMetrics := correlationrf.TrainForest(trainSet, cfg)

	// Evaluate against the organization's real labeled samples (+ seed baseline).
	seedEval := correlationrf.EvaluateForest(correlationrf.DefaultSeedForest(), orgSamples)
	candEval := correlationrf.EvaluateForest(candidate, orgSamples)
	if !correlationrf.ShouldPromote(candEval, seedEval) && !correlationrf.ShouldPromote(oobMetrics, correlationrf.DefaultSeedForest().Metrics) {
		log.Printf("[CorrelationRF] org=%s candidate rejected by promotion gate (candTop1=%.3f seedTop1=%.3f)",
			orgID, candEval.Top1Accuracy, seedEval.Top1Accuracy)
		return false, nil
	}

	candidate.Metrics = correlationrf.EvalMetrics{
		SampleCount:  len(orgSamples),
		GroupCount:   realGroupCount,
		Top1Accuracy: candEval.Top1Accuracy,
		BrierScore:   candEval.BrierScore,
	}
	rawJSON, err := candidate.MarshalJSONString()
	if err != nil {
		return false, err
	}

	rec := model.CorrelationModelRecord{
		OrgID:          orgID,
		FeatureVersion: correlationrf.FeatureVersion,
		SampleCount:    len(orgSamples),
		GroupCount:     realGroupCount,
		Top1Accuracy:   candEval.Top1Accuracy,
		ModelJSON:      rawJSON,
	}
	if err := store.SaveCorrelationModel(rec); err != nil {
		return false, err
	}

	// Read back UpdatedAt if available.
	if persisted, gerr := store.GetCorrelationModel(orgID, correlationrf.FeatureVersion); gerr == nil && persisted != nil {
		rec = *persisted
	}

	c.corr.mu.Lock()
	c.corr.hydrated[orgID] = true
	c.corr.forests[orgID] = candidate
	c.corr.records[orgID] = rec
	c.corr.mu.Unlock()

	if c.monitorManager != nil {
		c.monitorManager.SetOrgCorrelationForest(orgID, candidate)
	}
	log.Printf("[CorrelationRF] org=%s promoted trained forest (groups=%d samples=%d top1=%.3f)",
		orgID, realGroupCount, len(orgSamples), candEval.Top1Accuracy)
	return true, nil
}

// GetCorrelationModelStatus returns metadata and top feature importances of the
// organization's active Random Forest model.
func (c *AppController) GetCorrelationModelStatus(orgID string) (CorrelationModelStatus, error) {
	orgID = strings.TrimSpace(orgID)
	if orgID == "" {
		return CorrelationModelStatus{}, model.ErrOrgRequired
	}
	forest := c.EnsureOrgCorrelationModel(orgID)

	totalGroups := 0
	if store, ok := c.correlationRepo(); ok {
		if n, err := store.CountCorrelationGroups(orgID, correlationrf.FeatureVersion); err == nil {
			totalGroups = n
		}
	}

	c.corr.mu.Lock()
	rec, hasTrained := c.corr.records[orgID]
	c.corr.mu.Unlock()

	status := CorrelationModelStatus{
		ActiveSource:   "seed",
		FeatureVersion: correlationrf.FeatureVersion,
		SampleCount:    forest.Metrics.SampleCount,
		GroupCount:     totalGroups,
		Top1Accuracy:   forest.Metrics.Top1Accuracy,
		TopFeatures:    topFeatureImportances(forest.FeatureImportances, 5),
	}
	if hasTrained && rec.ModelJSON != "" {
		status.ActiveSource = "trained"
		status.SampleCount = rec.SampleCount
		status.TrainedGroups = rec.GroupCount
		status.Top1Accuracy = rec.Top1Accuracy
		status.UpdatedAt = rec.UpdatedAt
	}
	return status, nil
}

func topFeatureImportances(imp [correlationrf.NumFeatures]float64, topN int) []FeatureImportanceItem {
	items := make([]FeatureImportanceItem, 0, correlationrf.NumFeatures)
	for i, val := range imp {
		if val <= 0 {
			continue
		}
		items = append(items, FeatureImportanceItem{
			Name:       correlationrf.FeatureNames[i],
			Importance: val,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Importance > items[j].Importance })
	if len(items) > topN {
		items = items[:topN]
	}
	return items
}
