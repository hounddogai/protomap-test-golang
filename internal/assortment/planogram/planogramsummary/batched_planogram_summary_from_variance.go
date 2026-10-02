package planogramsummary

import (
	delistingvariance "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/variance"
)

func SummarizeDefaultDelistingVariancesForSummary(items []*delistingvariance.DefaultDelistingVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveBatchedPlanogramSummariesFromVariance(items []*delistingvariance.DefaultDelistingVariance) []*BatchedPlanogramSummary {
	out := []*BatchedPlanogramSummary{}
	for _, item := range items {
		derived := NewBatchedPlanogramSummary(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveBatchedPlanogramSummary(item *BatchedPlanogramSummary) string {
	return delistingvariance.DefaultDelistingVarianceBucket(item.ProjectedExposure())
}
