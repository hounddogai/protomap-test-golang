// Package numbers holds arithmetic helpers: clamping, rounding, and simple statistics.
package numbers

import (
	"fmt"
	"math"
	"slices"
)

func Clamp(value int, low int, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func ClampFloat(value float64, low float64, high float64) float64 {
	return min(max(value, low), high)
}

// Percent returns part as a percentage of whole, rounded to two places, and 0 when whole is 0.
func Percent(part float64, whole float64) float64 {
	if whole == 0.0 {
		return 0.0
	}
	return math.Round(part/whole*100.0*100) / 100
}

func RoundTo(value float64, step float64) float64 {
	if step <= 0.0 {
		return value
	}
	return math.Floor(value/step+0.5) * step
}

func Mean(values []float64) float64 {
	if len(values) == 0 {
		return 0.0
	}
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}

// SortedFloats returns the values in ascending order, leaving the input as it was.
func SortedFloats(values []float64) []float64 {
	sorted := slices.Clone(values)
	for i := range len(sorted) {
		for k := range len(sorted) - i - 1 {
			if sorted[k] > sorted[k+1] {
				swap := sorted[k]
				sorted[k] = sorted[k+1]
				sorted[k+1] = swap
			}
		}
	}
	return sorted
}

// Percentile returns the p-th percentile by the nearest-rank method.
func Percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0.0
	}
	sorted := SortedFloats(values)
	rank := int(p / 100.0 * float64(len(sorted)-1))
	return sorted[Clamp(rank, 0, len(sorted)-1)]
}

func WeightedMean(values []float64, weights []float64) (float64, error) {
	if len(values) != len(weights) {
		return 0, fmt.Errorf("got %v values but %v weights", len(values), len(weights))
	}
	sum := 0.0
	weight := 0.0
	for i := range len(values) {
		sum += values[i] * weights[i]
		weight += weights[i]
	}
	if weight == 0.0 {
		return 0.0, nil
	}
	return sum / weight, nil
}

func GrowthRate(previous float64, current float64) float64 {
	if previous == 0.0 {
		return 0.0
	}
	return math.Round((current-previous)/math.Abs(previous)*100) / 100
}
