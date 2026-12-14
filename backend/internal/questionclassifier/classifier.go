// Package questionclassifier provides dependency-free CPU inference for the
// 4-class TikTok live chat classifier (question, request, statement, noise).
// Supports both v1 hashed n-gram linear models and v2 Char-CNN models.
package questionclassifier

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"strings"
	"sync"
	"unicode"
)

const (
	Dim                 = 4096
	defaultMaxLen       = 350
	defaultQuestionTau  = 0.20
	padToken            = 0
	unkToken            = 1
)

//go:embed model.json.gz
var embeddedModelGZ []byte

var (
	embeddedOnce  sync.Once
	embeddedModel *Model
	embeddedErr   error
)

// LoadEmbedded loads and caches the embedded Char-CNN model (gzipped JSON).
func LoadEmbedded() (*Model, error) {
	embeddedOnce.Do(func() {
		embeddedModel, embeddedErr = LoadGzip(embeddedModelGZ)
	})
	return embeddedModel, embeddedErr
}

// LoadGzip decompresses a gzip-encoded model JSON and loads it.
func LoadGzip(gz []byte) (*Model, error) {
	r, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, fmt.Errorf("questionclassifier: open gzip: %w", err)
	}
	defer r.Close()
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("questionclassifier: read gzip: %w", err)
	}
	return Load(raw)
}

type convLayer struct {
	kernel  int
	pad     int
	filters int
	emb     int
	// weights flattened as [filter][kOffset][emb] for sequential dot-product access.
	weights []float32
	bias    []float32
}

type charCNN struct {
	emb      int
	filters  int
	maxLen   int
	vocab    map[rune]int
	embRows  int
	embW     []float32 // flattened [vocabRow][emb]
	convs    []convLayer
	fcW      [4][]float32 // [class][totalFilters]
	fcB      [4]float32
	totalFlt int
}

// Model holds either a v1 linear model or a v2 Char-CNN model.
type Model struct {
	Version           int          `json:"version"`
	ModelType         string       `json:"model,omitempty"`
	QuestionThreshold float64      `json:"question_threshold,omitempty"`
	Weights           [][4]float64 `json:"weights,omitempty"`
	Bias              [4]float64   `json:"bias,omitempty"`

	cnn *charCNN
}

type rawV2Model struct {
	Version           int             `json:"version"`
	Model             string          `json:"model"`
	QuestionThreshold float64         `json:"question_threshold"`
	Emb               int             `json:"emb"`
	Filters           int             `json:"filters"`
	Kernels           []int           `json:"kernels"`
	MaxLen            int             `json:"max_len"`
	Vocab             map[string]int  `json:"vocab"`
	EmbW              [][]float32     `json:"emb_w"`
	ConvsW            [][][][]float32 `json:"convs_w"` // [layer][filter][emb][k]
	ConvsB            [][]float32     `json:"convs_b"`
	FcW               [][]float32     `json:"fc_w"` // [4][totalFilters]
	FcB               []float32       `json:"fc_b"`
}

// Load parses a v1 linear or v2 Char-CNN model from JSON bytes.
func Load(data []byte) (*Model, error) {
	var header struct {
		Version int    `json:"version"`
		Model   string `json:"model"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return nil, err
	}
	switch header.Version {
	case 1:
		var m Model
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, err
		}
		if len(m.Weights) != Dim {
			return nil, fmt.Errorf("invalid classifier model")
		}
		if m.QuestionThreshold <= 0 {
			m.QuestionThreshold = 0.5
		}
		return &m, nil
	case 2:
		return loadV2CharCNN(data)
	default:
		return nil, fmt.Errorf("invalid classifier model version: %d", header.Version)
	}
}

func loadV2CharCNN(data []byte) (*Model, error) {
	var raw rawV2Model
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	if raw.Model != "charcnn" || raw.Emb <= 0 || raw.Filters <= 0 || len(raw.Kernels) == 0 {
		return nil, fmt.Errorf("invalid charcnn model header")
	}
	if len(raw.ConvsW) != len(raw.Kernels) || len(raw.ConvsB) != len(raw.Kernels) {
		return nil, fmt.Errorf("charcnn conv layer count mismatch")
	}
	if len(raw.FcW) != 4 || len(raw.FcB) != 4 {
		return nil, fmt.Errorf("charcnn fc output must have 4 classes")
	}
	vocab := make(map[rune]int, len(raw.Vocab))
	for s, id := range raw.Vocab {
		rs := []rune(s)
		if len(rs) == 1 && id >= 0 && id < len(raw.EmbW) {
			vocab[rs[0]] = id
		}
	}
	embRows := len(raw.EmbW)
	if embRows < 2 {
		return nil, fmt.Errorf("charcnn embedding table too small")
	}
	embFlat := make([]float32, embRows*raw.Emb)
	for i, row := range raw.EmbW {
		if len(row) != raw.Emb {
			return nil, fmt.Errorf("charcnn embedding row %d len %d != %d", i, len(row), raw.Emb)
		}
		copy(embFlat[i*raw.Emb:], row)
	}

	convs := make([]convLayer, len(raw.Kernels))
	totalFlt := 0
	for li, k := range raw.Kernels {
		w4 := raw.ConvsW[li]
		b1 := raw.ConvsB[li]
		if len(w4) != raw.Filters || len(b1) != raw.Filters {
			return nil, fmt.Errorf("charcnn conv %d filter mismatch", li)
		}
		// Transpose [filter][emb][k] -> flat [filter][kOffset][emb] for cache-friendly dot products.
		flat := make([]float32, raw.Filters*k*raw.Emb)
		for f := 0; f < raw.Filters; f++ {
			if len(w4[f]) != raw.Emb {
				return nil, fmt.Errorf("charcnn conv %d filter %d emb mismatch", li, f)
			}
			for e := 0; e < raw.Emb; e++ {
				if len(w4[f][e]) != k {
					return nil, fmt.Errorf("charcnn conv %d filter %d kernel mismatch", li, f)
				}
				for j := 0; j < k; j++ {
					flat[(f*k+j)*raw.Emb+e] = w4[f][e][j]
				}
			}
		}
		bias := make([]float32, raw.Filters)
		copy(bias, b1)
		convs[li] = convLayer{
			kernel:  k,
			pad:     k / 2,
			filters: raw.Filters,
			emb:     raw.Emb,
			weights: flat,
			bias:    bias,
		}
		totalFlt += raw.Filters
	}

	var fcW [4][]float32
	var fcB [4]float32
	for c := 0; c < 4; c++ {
		if len(raw.FcW[c]) != totalFlt {
			return nil, fmt.Errorf("charcnn fc class %d width %d != %d", c, len(raw.FcW[c]), totalFlt)
		}
		fcW[c] = make([]float32, totalFlt)
		copy(fcW[c], raw.FcW[c])
		fcB[c] = raw.FcB[c]
	}

	maxLen := raw.MaxLen
	if maxLen <= 0 {
		maxLen = defaultMaxLen
	}
	tau := raw.QuestionThreshold
	if tau <= 0 || tau >= 1 {
		tau = defaultQuestionTau
	}
	return &Model{
		Version:           2,
		ModelType:         "charcnn",
		QuestionThreshold: tau,
		cnn: &charCNN{
			emb:      raw.Emb,
			filters:  raw.Filters,
			maxLen:   maxLen,
			vocab:    vocab,
			embRows:  embRows,
			embW:     embFlat,
			convs:    convs,
			fcW:      fcW,
			fcB:      fcB,
			totalFlt: totalFlt,
		},
	}, nil
}

// IsQuestion reports whether text passes the calibrated question threshold.
func (m *Model) IsQuestion(text string) bool {
	if m == nil {
		return false
	}
	tau := m.QuestionThreshold
	if tau <= 0 {
		tau = defaultQuestionTau
	}
	return m.Predict(text)[0] >= tau
}

// Predict returns probabilities in question, request, statement, noise order.
func (m *Model) Predict(text string) [4]float64 {
	if m == nil {
		return [4]float64{0.25, 0.25, 0.25, 0.25}
	}
	if m.cnn != nil {
		return m.cnn.predict(text)
	}
	return m.predictLinear(text)
}

func (m *Model) predictLinear(text string) [4]float64 {
	r := []rune("^" + strings.ToLower(strings.TrimSpace(text)) + "$")
	var z [4]float64
	count := 0
	for n := 2; n <= 4; n++ {
		for i := 0; i+n <= len(r); i++ {
			h := fnv.New32a()
			_, _ = h.Write([]byte(string(r[i : i+n])))
			w := m.Weights[h.Sum32()%Dim]
			for j := range z {
				z[j] += w[j]
			}
			count++
		}
	}
	return softmax4(z, count, m.Bias)
}

func (c *charCNN) predict(text string) [4]float64 {
	folded := foldText(text)
	var idsBuf [defaultMaxLen]int
	ids := idsBuf[:0]
	for _, r := range folded {
		if len(ids) >= c.maxLen {
			break
		}
		if id, ok := c.vocab[r]; ok {
			ids = append(ids, id)
		} else {
			ids = append(ids, unkToken)
		}
	}
	L := len(ids)
	if L == 0 {
		// Mirror PyTorch empty input: masked_fill(-1e9) -> all pooled features = -1e9.
		return [4]float64{0.25, 0.25, 0.25, 0.25}
	}

	emb := c.emb
	embW := c.embW
	var hBuf [512]float32
	h := hBuf[:c.totalFlt]
	if c.totalFlt > len(hBuf) {
		h = make([]float32, c.totalFlt)
	}

	offset := 0
	var rowAccBuf [256]float32
	for li := range c.convs {
		layer := &c.convs[li]
		k := layer.kernel
		pad := layer.pad
		filters := layer.filters
		w := layer.weights
		bias := layer.bias
		out := h[offset : offset+filters]
		for f := 0; f < filters; f++ {
			out[f] = 0 // ReLU(x) >= 0 and mask is all-true for L > 0.
		}
		rowAcc := rowAccBuf[:filters]
		if filters > len(rowAccBuf) {
			rowAcc = make([]float32, filters)
		}

		for t := 0; t < L; t++ {
			copy(rowAcc, bias)
			for j := 0; j < k; j++ {
				pos := t + j - pad
				if pos < 0 || pos >= L {
					continue
				}
				eRow := embW[ids[pos]*emb : ids[pos]*emb+emb]
				jOff := j * emb
				stride := k * emb
				if emb == 50 {
					_ = eRow[49]
					for f := 0; f < filters; f++ {
						wRow := w[f*stride+jOff : f*stride+jOff+50]
						_ = wRow[49]
						var s0, s1, s2, s3, s4 float32
						for d := 0; d < 50; d += 5 {
							s0 += eRow[d] * wRow[d]
							s1 += eRow[d+1] * wRow[d+1]
							s2 += eRow[d+2] * wRow[d+2]
							s3 += eRow[d+3] * wRow[d+3]
							s4 += eRow[d+4] * wRow[d+4]
						}
						rowAcc[f] += (s0 + s1) + (s2 + s3) + s4
					}
				} else {
					for f := 0; f < filters; f++ {
						wRow := w[f*stride+jOff : f*stride+jOff+emb]
						var dot float32
						for d := 0; d < emb; d++ {
							dot += eRow[d] * wRow[d]
						}
						rowAcc[f] += dot
					}
				}
			}
			for f := 0; f < filters; f++ {
				if rowAcc[f] > out[f] {
					out[f] = rowAcc[f]
				}
			}
		}
		offset += filters
	}

	var logits [4]float64
	maxLogit := math.Inf(-1)
	for cls := 0; cls < 4; cls++ {
		acc := c.fcB[cls]
		w := c.fcW[cls]
		for i := 0; i < c.totalFlt; i++ {
			acc += h[i] * w[i]
		}
		logits[cls] = float64(acc)
		if logits[cls] > maxLogit {
			maxLogit = logits[cls]
		}
	}
	sum := 0.0
	for cls := 0; cls < 4; cls++ {
		logits[cls] = math.Exp(logits[cls] - maxLogit)
		sum += logits[cls]
	}
	for cls := 0; cls < 4; cls++ {
		logits[cls] /= sum
	}
	return logits
}

func softmax4(z [4]float64, count int, bias [4]float64) [4]float64 {
	maxVal := math.Inf(-1)
	for j := range z {
		if count > 0 {
			z[j] /= float64(count)
		}
		z[j] += bias[j]
		if z[j] > maxVal {
			maxVal = z[j]
		}
	}
	sum := 0.0
	for j := range z {
		z[j] = math.Exp(z[j] - maxVal)
		sum += z[j]
	}
	for j := range z {
		z[j] /= sum
	}
	return z
}

// foldText mirrors Python's NFD + strip Mn + lower() for PT-BR without external deps.
func foldText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		switch r {
		case 'á', 'à', 'â', 'ã', 'ä', 'å':
			b.WriteByte('a')
		case 'é', 'è', 'ê', 'ë':
			b.WriteByte('e')
		case 'í', 'ì', 'î', 'ï':
			b.WriteByte('i')
		case 'ó', 'ò', 'ô', 'õ', 'ö':
			b.WriteByte('o')
		case 'ú', 'ù', 'û', 'ü':
			b.WriteByte('u')
		case 'ç':
			b.WriteByte('c')
		case 'ñ':
			b.WriteByte('n')
		case 'ý', 'ÿ':
			b.WriteByte('y')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
