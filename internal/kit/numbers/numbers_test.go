package numbers

import (
	"testing"
)

func TestClampsIntoRange(t *testing.T) {
	if got, want := Clamp(12, 0, 10), 10; got != want {
		t.Errorf("high: got %v, want %v", got, want)
	}
	if got, want := Clamp(-3, 0, 10), 0; got != want {
		t.Errorf("low: got %v, want %v", got, want)
	}
	if got, want := Percent(1.0, 4.0), 25.0; got != want {
		t.Errorf("percent: got %v, want %v", got, want)
	}
}

func TestFindsTheMedianByRank(t *testing.T) {
	if got, want := Percentile([]float64{5.0, 1.0, 3.0}, 50.0), 3.0; got != want {
		t.Errorf("median: got %v, want %v", got, want)
	}
	if got, want := Mean([]float64{}), 0.0; got != want {
		t.Errorf("empty mean: got %v, want %v", got, want)
	}
	if _, err := WeightedMean([]float64{1.0}, []float64{}); err == nil {
		t.Errorf("expected mismatched weights to fail")
	}
}
