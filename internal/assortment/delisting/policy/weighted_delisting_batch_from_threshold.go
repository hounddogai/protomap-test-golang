package policy

import (
	facingestimate "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/estimate"
)

func SummarizeDefaultFacingThresholdsForBatch(items []*facingestimate.DefaultFacingThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveWeightedDelistingBatchesFromThreshold(items []*facingestimate.DefaultFacingThreshold) []*WeightedDelistingBatch {
	out := []*WeightedDelistingBatch{}
	for _, item := range items {
		derived := NewWeightedDelistingBatch(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateWeightedDelistingBatch(item *WeightedDelistingBatch) string {
	return facingestimate.NormalizeLegacyFacingVarianceCode(item.Code)
}
