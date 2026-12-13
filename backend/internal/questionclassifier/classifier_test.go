package questionclassifier

import (
	"encoding/json"
	"math"
	"testing"
)

func TestPredict(t *testing.T) {
	m := Model{Version: 1, Weights: make([][4]float64, Dim), Bias: [4]float64{2,0,0,0}}
	data, err := json.Marshal(m)
	if err != nil { t.Fatal(err) }
	loaded, err := Load(data)
	if err != nil { t.Fatal(err) }
	p := loaded.Predict("vc é casado")
	if p[0] <= p[1] || math.Abs(p[0]+p[1]+p[2]+p[3]-1) > 1e-9 { t.Fatal(p) }
}

func TestInvalidModel(t *testing.T) {
	if _, err := Load([]byte("{}")); err == nil { t.Fatal("expected error") }
}
