package rule

import (
	delistingtier "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/tier"
)

func SummarizeDelistingTiersForBundle(items []*delistingtier.DelistingTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DerivePlanogramBundlesFromTier(items []*delistingtier.DelistingTier) []*PlanogramBundle {
	out := []*PlanogramBundle{}
	for _, item := range items {
		derived := NewPlanogramBundle(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolvePlanogramBundle(item *PlanogramBundle) string {
	return delistingtier.DelistingGroupBucket(item.AdjustedVolume())
}
