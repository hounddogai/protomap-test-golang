package estimate

import (
	delistingvariance "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/variance"
)

func SummarizeDefaultDelistingVariancesForSnapshot(items []*delistingvariance.DefaultDelistingVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveFacingSnapshotsFromVariance(items []*delistingvariance.DefaultDelistingVariance) []*FacingSnapshot {
	out := []*FacingSnapshot{}
	for _, item := range items {
		derived := NewFacingSnapshot(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanFacingSnapshot(item *FacingSnapshot) string {
	return delistingvariance.DefaultDelistingVarianceBucket(item.NetValue())
}
