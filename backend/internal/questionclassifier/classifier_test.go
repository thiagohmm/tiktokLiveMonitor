package questionclassifier

import (
	"encoding/json"
	"math"
	"testing"
)

func TestPredictLinearV1(t *testing.T) {
	m := Model{Version: 1, Weights: make([][4]float64, Dim), Bias: [4]float64{2, 0, 0, 0}}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	p := loaded.Predict("vc é casado")
	if p[0] <= p[1] || math.Abs(p[0]+p[1]+p[2]+p[3]-1) > 1e-9 {
		t.Fatal(p)
	}
}

func TestInvalidModel(t *testing.T) {
	if _, err := Load([]byte("{}")); err == nil {
		t.Fatal("expected error")
	}
}

func TestEmbeddedCharCNNParityWithPyTorch(t *testing.T) {
	m, err := LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded failed: %v", err)
	}
	if m.Version != 2 || m.ModelType != "charcnn" {
		t.Fatalf("unexpected model metadata: version=%d type=%q", m.Version, m.ModelType)
	}

	// Golden vectors exported directly from PyTorch model-cnn-v4.json (rounded 5 decimals).
	cases := []struct {
		text string
		want [4]float64
		isQ  bool
	}{
		{
			text: "Carlos Alberto sente falta de mim?",
			want: [4]float64{0.976752, 0.007848, 0.006246, 0.009154},
			isQ:  true,
		},
		{
			text: "boa noite como funciona",
			want: [4]float64{0.074679, 0.008130, 0.874674, 0.042517},
			isQ:  false,
		},
		{
			text: "obrigada mama amei a live",
			want: [4]float64{0.001407, 0.000578, 0.997698, 0.000317},
			isQ:  false,
		},
		{
			text: "kkkkkkk",
			want: [4]float64{0.012156, 0.012002, 0.029410, 0.946432},
			isQ:  false,
		},
		{
			text: "responde eu",
			want: [4]float64{0.027518, 0.920191, 0.032949, 0.019342},
			isQ:  false,
		},
		{
			text: "Coração de Dedo enviado, vai voltar comigo",
			want: [4]float64{0.968479, 0.007715, 0.016362, 0.007444},
			isQ:  true,
		},
	}

	const tol = 1e-4
	for _, tc := range cases {
		got := m.Predict(tc.text)
		sum := got[0] + got[1] + got[2] + got[3]
		if math.Abs(sum-1.0) > 1e-6 {
			t.Errorf("%q: probs sum=%f != 1", tc.text, sum)
		}
		for i := 0; i < 4; i++ {
			if diff := math.Abs(got[i] - tc.want[i]); diff > tol {
				t.Errorf("%q class %d: got %.6f want %.6f (diff %.6f > %g)", tc.text, i, got[i], tc.want[i], diff, tol)
			}
		}
		if m.IsQuestion(tc.text) != tc.isQ {
			t.Errorf("%q: IsQuestion=%v want %v (p_q=%.4f)", tc.text, m.IsQuestion(tc.text), tc.isQ, got[0])
		}
	}
}

func BenchmarkEmbeddedCharCNNPredict(b *testing.B) {
	m, err := LoadEmbedded()
	if err != nil {
		b.Fatal(err)
	}
	// Mensagem típica de live (mediana do dataset = 27-30 chars).
	msg := "Carlos Alberto vai voltar?"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.Predict(msg)
	}
}
