package evaluation

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestRolloutCompatibilityVectors(t *testing.T) {
	type vector struct {
		Name           string `json:"name"`
		FlagKey        string `json:"flagKey"`
		AttributePath  string `json:"attributePath"`
		AttributeValue string `json:"attributeValue"`
		Bucket         uint32 `json:"bucket"`
	}

	body, err := os.ReadFile("testdata/rollout_vectors.json")

	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	var vectors []vector

	if err := json.Unmarshal(body, &vectors); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	for _, vector := range vectors {
		t.Run(vector.Name, func(t *testing.T) {
			got := rolloutBucket(vector.FlagKey, vector.AttributePath, vector.AttributeValue)

			if got != vector.Bucket {
				t.Fatalf("rolloutBucket() = %d, want %d", got, vector.Bucket)
			}
		})
	}
}

func TestJavaScriptNumberStringCompatibility(t *testing.T) {
	tests := []struct {
		name  string
		value float64
		want  string
	}{
		{"negative zero", math.Copysign(0, -1), "0"},
		{"smallest subnormal", math.SmallestNonzeroFloat64, "5e-324"},
		{"decimal lower threshold", 1e-6, "0.000001"},
		{"exponential lower threshold", 1e-7, "1e-7"},
		{"decimal upper threshold", 1e20, "100000000000000000000"},
		{"exponential upper threshold", 1e21, "1e+21"},
		{"rounding boundary", 1.0000000000000002, "1.0000000000000002"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := javascriptNumberString(test.value); got != test.want {
				t.Fatalf("javascriptNumberString(%g) = %q, want %q", test.value, got, test.want)
			}
		})
	}
}
