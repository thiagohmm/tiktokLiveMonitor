package correlationrf

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
)

const (
	// DefaultThreshold is the minimum forest probability required to emit a match.
	DefaultThreshold = 0.34
)

// Sample is one labeled candidate message inside a gift correlation group.
type Sample struct {
	GroupID  string
	Features [NumFeatures]float64
	Label    int     // 1 = intended question/request, 0 = noise/other
	Weight   float64 // optional sample weight (defaults to 1.0)
}

// Node is one split or leaf in a flat binary decision tree.
// Left == -1 marks a leaf whose positive class probability is Prob.
type Node struct {
	Feature   int     `json:"f"`
	Threshold float64 `json:"t"`
	Left      int     `json:"l"`
	Right     int     `json:"r"`
	Prob      float64 `json:"p"`
}

// Tree is a single CART decision tree stored as a flat node slice (root = 0).
type Tree struct {
	Nodes []Node `json:"nodes"`
}

// EvalMetrics summarizes Out-of-Bag / validation quality of a Forest.
type EvalMetrics struct {
	SampleCount  int     `json:"sampleCount"`
	GroupCount   int     `json:"groupCount"`
	Top1Accuracy float64 `json:"top1Accuracy"`
	BrierScore   float64 `json:"brierScore"`
}

// Forest is an ensemble of binary decision trees trained via group bootstrap
// bagging and random feature subspaces. Immutable once constructed, safe for
// concurrent lock-free PredictProba calls.
type Forest struct {
	Version            int                  `json:"version"`
	FeatureVersion     int                  `json:"featureVersion"`
	Source             string               `json:"source"` // "rf-seed" | "rf-org"
	Threshold          float64              `json:"threshold"`
	Trees              []Tree               `json:"trees"`
	FeatureImportances [NumFeatures]float64 `json:"featureImportances"`
	Metrics            EvalMetrics          `json:"metrics"`
}

// TrainConfig controls Random Forest hyperparameters.
type TrainConfig struct {
	NumTrees        int
	MaxDepth        int
	MinSamplesSplit int
	MinSamplesLeaf  int
	Mtry            int
	Seed            uint64
	Source          string
}

// DefaultTrainConfig returns balanced hyperparameters suited for 22 tabular features.
func DefaultTrainConfig() TrainConfig {
	return TrainConfig{
		NumTrees:        75,
		MaxDepth:        7,
		MinSamplesSplit: 6,
		MinSamplesLeaf:  2,
		Mtry:            5,
		Seed:            20261128,
		Source:          "rf-org",
	}
}

// PredictProba returns P(y=1 | x) in [0, 1] averaged across all trees.
// Candidates with zero authorship/mention link to the gift donor (x[0..2] == 0)
// cannot belong to the gift and deterministically score 0.
func (f *Forest) PredictProba(x [NumFeatures]float64) float64 {
	if f == nil || len(f.Trees) == 0 {
		return 0
	}
	if x[0] <= 0 && x[1] <= 0 && x[2] <= 0 {
		return 0
	}
	sum := 0.0
	validTrees := 0
	for i := range f.Trees {
		nodes := f.Trees[i].Nodes
		if len(nodes) == 0 {
			continue
		}
		validTrees++
		idx := 0
		for steps := 0; steps < len(nodes); steps++ {
			n := nodes[idx]
			if n.Left < 0 || n.Right < 0 {
				sum += n.Prob
				break
			}
			if n.Feature >= 0 && n.Feature < NumFeatures && x[n.Feature] <= n.Threshold {
				idx = n.Left
			} else {
				idx = n.Right
			}
			if idx < 0 || idx >= len(nodes) {
				sum += n.Prob
				break
			}
		}
	}
	if validTrees == 0 {
		return 0
	}
	return sum / float64(validTrees)
}

// RankCandidates scores every candidate vector and returns the index of the
// highest-probability candidate (-1 when empty) along with all probabilities.
func (f *Forest) RankCandidates(vectors [][NumFeatures]float64) (int, []float64) {
	if len(vectors) == 0 {
		return -1, nil
	}
	scores := make([]float64, len(vectors))
	bestIdx := 0
	for i, v := range vectors {
		scores[i] = f.PredictProba(v)
		if scores[i] > scores[bestIdx] {
			bestIdx = i
		}
	}
	return bestIdx, scores
}

// EffectiveThreshold returns the configured probability cutoff.
func (f *Forest) EffectiveThreshold() float64 {
	if f == nil || f.Threshold <= 0 {
		return DefaultThreshold
	}
	return f.Threshold
}

// ConfidenceBand maps a predicted probability into "high", "medium", "low" or "" (below cutoff).
func (f *Forest) ConfidenceBand(prob float64) string {
	cutoff := f.EffectiveThreshold()
	switch {
	case prob < cutoff:
		return ""
	case prob >= 0.72:
		return "high"
	case prob >= 0.50:
		return "medium"
	default:
		return "low"
	}
}

// MarshalJSONString serializes the forest for persistence in PostgreSQL.
func (f *Forest) MarshalJSONString() (string, error) {
	raw, err := json.Marshal(f)
	if err != nil {
		return "", fmt.Errorf("marshal forest: %w", err)
	}
	return string(raw), nil
}

// ParseForestJSON deserializes and validates a persisted Forest snapshot.
func ParseForestJSON(raw string) (*Forest, error) {
	var f Forest
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		return nil, fmt.Errorf("unmarshal forest: %w", err)
	}
	if f.FeatureVersion != FeatureVersion {
		return nil, fmt.Errorf("incompatible feature version: got %d, want %d", f.FeatureVersion, FeatureVersion)
	}
	if len(f.Trees) == 0 {
		return nil, fmt.Errorf("empty forest")
	}
	return &f, nil
}

// ShouldPromote decides whether a newly trained forest is at least as reliable
// as the reference forest on validation groups.
func ShouldPromote(candidate, baseline EvalMetrics) bool {
	if candidate.GroupCount == 0 {
		return false
	}
	if candidate.Top1Accuracy > baseline.Top1Accuracy+0.005 {
		return true
	}
	return candidate.Top1Accuracy >= baseline.Top1Accuracy-0.015 &&
		candidate.BrierScore <= baseline.BrierScore+0.015
}

// TrainForest builds a Random Forest with group-level bootstrap sampling,
// class-balanced Gini splits and Out-of-Bag (OOB) ranking evaluation.
func TrainForest(samples []Sample, cfg TrainConfig) (*Forest, EvalMetrics) {
	if cfg.NumTrees < 1 {
		cfg.NumTrees = 75
	}
	if cfg.MaxDepth < 1 {
		cfg.MaxDepth = 7
	}
	if cfg.MinSamplesSplit < 2 {
		cfg.MinSamplesSplit = 6
	}
	if cfg.MinSamplesLeaf < 1 {
		cfg.MinSamplesLeaf = 2
	}
	if cfg.Mtry < 1 || cfg.Mtry > NumFeatures {
		cfg.Mtry = 5
	}
	if cfg.Source == "" {
		cfg.Source = "rf-org"
	}

	// Group samples by GroupID so candidates of the same gift stay together.
	groupOrder := make([]string, 0)
	groupMap := make(map[string][]int)
	posTotal, negTotal := 0.0, 0.0
	weights := make([]float64, len(samples))

	for i, s := range samples {
		gid := s.GroupID
		if gid == "" {
			gid = fmt.Sprintf("s-%d", i)
		}
		if _, exists := groupMap[gid]; !exists {
			groupOrder = append(groupOrder, gid)
		}
		groupMap[gid] = append(groupMap[gid], i)
		w := s.Weight
		if w <= 0 {
			w = 1.0
		}
		weights[i] = w
		if s.Label == 1 {
			posTotal += w
		} else {
			negTotal += w
		}
	}

	if len(samples) == 0 || posTotal == 0 || negTotal == 0 {
		return &Forest{
			Version:        1,
			FeatureVersion: FeatureVersion,
			Source:         cfg.Source,
			Threshold:      DefaultThreshold,
		}, EvalMetrics{}
	}

	// Balanced class weights so positive questions and negative noise have equal prior mass.
	totalMass := posTotal + negTotal
	posScale := totalMass / (2.0 * posTotal)
	negScale := totalMass / (2.0 * negTotal)
	balancedWeights := make([]float64, len(samples))
	for i, s := range samples {
		if s.Label == 1 {
			balancedWeights[i] = weights[i] * posScale
		} else {
			balancedWeights[i] = weights[i] * negScale
		}
	}

	rng := rand.New(rand.NewPCG(cfg.Seed, cfg.Seed^0x9e3779b97f4a7c15))
	trees := make([]Tree, 0, cfg.NumTrees)
	var importances [NumFeatures]float64

	oobSum := make([]float64, len(samples))
	oobCount := make([]int, len(samples))
	nGroups := len(groupOrder)

	for t := 0; t < cfg.NumTrees; t++ {
		inBagGroup := make([]bool, nGroups)
		bagIndices := make([]int, 0, len(samples))
		for g := 0; g < nGroups; g++ {
			pick := rng.IntN(nGroups)
			inBagGroup[pick] = true
			bagIndices = append(bagIndices, groupMap[groupOrder[pick]]...)
		}

		builder := treeBuilder{
			samples:     samples,
			weights:     balancedWeights,
			cfg:         cfg,
			rng:         rng,
			importances: &importances,
		}
		tree := builder.build(bagIndices)
		trees = append(trees, tree)

		tmpForest := Forest{Trees: []Tree{tree}}
		for gIdx, gid := range groupOrder {
			if inBagGroup[gIdx] {
				continue
			}
			for _, sIdx := range groupMap[gid] {
				oobSum[sIdx] += tmpForest.PredictProba(samples[sIdx].Features)
				oobCount[sIdx]++
			}
		}
	}

	normalizeImportances(&importances)

	forest := &Forest{
		Version:            1,
		FeatureVersion:     FeatureVersion,
		Source:             cfg.Source,
		Threshold:          DefaultThreshold,
		Trees:              trees,
		FeatureImportances: importances,
	}

	preds := make([]float64, len(samples))
	for i := range samples {
		if oobCount[i] > 0 {
			preds[i] = oobSum[i] / float64(oobCount[i])
		} else {
			preds[i] = forest.PredictProba(samples[i].Features)
		}
	}
	metrics := evaluatePredictions(samples, groupOrder, groupMap, preds, DefaultThreshold)
	forest.Metrics = metrics
	return forest, metrics
}

// EvaluateForest computes ranking and calibration metrics of an existing forest on samples.
func EvaluateForest(f *Forest, samples []Sample) EvalMetrics {
	if f == nil || len(samples) == 0 {
		return EvalMetrics{}
	}
	groupOrder := make([]string, 0)
	groupMap := make(map[string][]int)
	preds := make([]float64, len(samples))
	for i, s := range samples {
		gid := s.GroupID
		if gid == "" {
			gid = fmt.Sprintf("s-%d", i)
		}
		if _, exists := groupMap[gid]; !exists {
			groupOrder = append(groupOrder, gid)
		}
		groupMap[gid] = append(groupMap[gid], i)
		preds[i] = f.PredictProba(s.Features)
	}
	return evaluatePredictions(samples, groupOrder, groupMap, preds, f.EffectiveThreshold())
}

func evaluatePredictions(samples []Sample, groupOrder []string, groupMap map[string][]int, preds []float64, threshold float64) EvalMetrics {
	brierSum := 0.0
	for i, s := range samples {
		y := 0.0
		if s.Label == 1 {
			y = 1.0
		}
		diff := preds[i] - y
		brierSum += diff * diff
	}

	correctGroups := 0
	totalGroups := 0
	for _, gid := range groupOrder {
		idxs := groupMap[gid]
		if len(idxs) == 0 {
			continue
		}
		totalGroups++
		bestIdx := idxs[0]
		hasPositive := false
		for _, idx := range idxs {
			if samples[idx].Label == 1 {
				hasPositive = true
			}
			if preds[idx] > preds[bestIdx] {
				bestIdx = idx
			}
		}
		if hasPositive {
			if samples[bestIdx].Label == 1 && preds[bestIdx] >= threshold {
				correctGroups++
			}
		} else {
			if preds[bestIdx] < threshold {
				correctGroups++
			}
		}
	}

	top1 := 0.0
	if totalGroups > 0 {
		top1 = float64(correctGroups) / float64(totalGroups)
	}
	return EvalMetrics{
		SampleCount:  len(samples),
		GroupCount:   totalGroups,
		Top1Accuracy: top1,
		BrierScore:   brierSum / float64(len(samples)),
	}
}

type treeBuilder struct {
	samples     []Sample
	weights     []float64
	cfg         TrainConfig
	rng         *rand.Rand
	nodes       []Node
	importances *[NumFeatures]float64
}

func (b *treeBuilder) build(indices []int) Tree {
	b.nodes = make([]Node, 0, 31)
	b.splitNode(indices, 0)
	return Tree{Nodes: b.nodes}
}

func (b *treeBuilder) splitNode(indices []int, depth int) int {
	nodeIdx := len(b.nodes)
	b.nodes = append(b.nodes, Node{Left: -1, Right: -1})

	w0, w1 := b.classMass(indices)
	totalW := w0 + w1
	prob := 0.0
	if totalW > 0 {
		prob = w1 / totalW
	}
	b.nodes[nodeIdx].Prob = prob

	if depth >= b.cfg.MaxDepth || len(indices) < b.cfg.MinSamplesSplit || w0 == 0 || w1 == 0 {
		return nodeIdx
	}

	parentGini := giniFromMass(w0, w1)
	bestFeat := -1
	bestThresh := 0.0
	bestGain := 1e-7

	var featPerm [NumFeatures]int
	for i := 0; i < NumFeatures; i++ {
		featPerm[i] = i
	}
	b.rng.Shuffle(NumFeatures, func(i, j int) {
		featPerm[i], featPerm[j] = featPerm[j], featPerm[i]
	})

	type pair struct {
		val float64
		idx int
	}
	pairs := make([]pair, len(indices))

	for m := 0; m < b.cfg.Mtry; m++ {
		f := featPerm[m]
		for k, sIdx := range indices {
			pairs[k] = pair{val: b.samples[sIdx].Features[f], idx: sIdx}
		}
		sort.Slice(pairs, func(i, j int) bool { return pairs[i].val < pairs[j].val })
		if pairs[0].val == pairs[len(pairs)-1].val {
			continue
		}

		leftW0, leftW1 := 0.0, 0.0
		for k := 0; k < len(pairs)-1; k++ {
			sIdx := pairs[k].idx
			if b.samples[sIdx].Label == 1 {
				leftW1 += b.weights[sIdx]
			} else {
				leftW0 += b.weights[sIdx]
			}
			leftCount := k + 1
			rightCount := len(pairs) - leftCount
			if leftCount < b.cfg.MinSamplesLeaf || rightCount < b.cfg.MinSamplesLeaf {
				continue
			}
			if pairs[k].val == pairs[k+1].val {
				continue
			}

			rightW0 := w0 - leftW0
			rightW1 := w1 - leftW1
			leftW := leftW0 + leftW1
			rightW := rightW0 + rightW1
			if leftW <= 0 || rightW <= 0 {
				continue
			}

			weightedChildGini := (leftW/totalW)*giniFromMass(leftW0, leftW1) +
				(rightW/totalW)*giniFromMass(rightW0, rightW1)
			gain := parentGini - weightedChildGini
			if gain > bestGain {
				bestGain = gain
				bestFeat = f
				bestThresh = 0.5 * (pairs[k].val + pairs[k+1].val)
			}
		}
	}

	if bestFeat < 0 {
		return nodeIdx
	}

	leftIdx := make([]int, 0, len(indices)/2)
	rightIdx := make([]int, 0, len(indices)/2)
	for _, sIdx := range indices {
		if b.samples[sIdx].Features[bestFeat] <= bestThresh {
			leftIdx = append(leftIdx, sIdx)
		} else {
			rightIdx = append(rightIdx, sIdx)
		}
	}
	if len(leftIdx) < b.cfg.MinSamplesLeaf || len(rightIdx) < b.cfg.MinSamplesLeaf {
		return nodeIdx
	}

	b.importances[bestFeat] += bestGain * totalW
	leftChild := b.splitNode(leftIdx, depth+1)
	rightChild := b.splitNode(rightIdx, depth+1)

	b.nodes[nodeIdx].Feature = bestFeat
	b.nodes[nodeIdx].Threshold = bestThresh
	b.nodes[nodeIdx].Left = leftChild
	b.nodes[nodeIdx].Right = rightChild
	return nodeIdx
}

func (b *treeBuilder) classMass(indices []int) (w0, w1 float64) {
	for _, idx := range indices {
		if b.samples[idx].Label == 1 {
			w1 += b.weights[idx]
		} else {
			w0 += b.weights[idx]
		}
	}
	return w0, w1
}

func giniFromMass(w0, w1 float64) float64 {
	total := w0 + w1
	if total <= 0 {
		return 0
	}
	p0 := w0 / total
	p1 := w1 / total
	return 1.0 - p0*p0 - p1*p1
}

func normalizeImportances(imp *[NumFeatures]float64) {
	sum := 0.0
	for _, v := range imp {
		if v > 0 && !math.IsNaN(v) {
			sum += v
		}
	}
	if sum <= 0 {
		return
	}
	for i := range imp {
		imp[i] = imp[i] / sum
	}
}
