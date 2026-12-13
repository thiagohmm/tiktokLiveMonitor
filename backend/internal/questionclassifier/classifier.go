// Package questionclassifier provides dependency-free CPU inference.
package questionclassifier

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"strings"
)

const Dim = 4096

type Model struct {
	Version int `json:"version"`
	Weights [][4]float64 `json:"weights"`
	Bias [4]float64 `json:"bias"`
}

func Load(data []byte) (*Model, error) {
	var m Model
	if err := json.Unmarshal(data, &m); err != nil { return nil, err }
	if m.Version != 1 || len(m.Weights) != Dim { return nil, fmt.Errorf("invalid classifier model") }
	return &m, nil
}

// Predict returns probabilities in question, request, statement, noise order.
func (m *Model) Predict(text string) [4]float64 {
	r := []rune("^" + strings.ToLower(strings.TrimSpace(text)) + "$")
	var z [4]float64
	count := 0
	for n := 2; n <= 4; n++ {
		for i := 0; i+n <= len(r); i++ {
			h := fnv.New32a()
			_, _ = h.Write([]byte(string(r[i:i+n])))
			w := m.Weights[h.Sum32()%Dim]
			for j := range z { z[j] += w[j] }
			count++
		}
	}
	max := math.Inf(-1)
	for j := range z {
		if count > 0 { z[j] /= float64(count) }
		z[j] += m.Bias[j]
		if z[j] > max { max = z[j] }
	}
	sum := 0.0
	for j := range z { z[j] = math.Exp(z[j]-max); sum += z[j] }
	for j := range z { z[j] /= sum }
	return z
}
