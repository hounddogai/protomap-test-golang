package allocation

import (
	rangereviewpreference "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/preference"
)

func SummarizeRangeReviewBaselinesForMapping(items []*rangereviewpreference.RangeReviewBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DerivePlanogramMappingsFromBaseline(items []*rangereviewpreference.RangeReviewBaseline) []*PlanogramMapping {
	out := []*PlanogramMapping{}
	for _, item := range items {
		derived := NewPlanogramMapping(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DerivePlanogramMapping(item *PlanogramMapping) float64 {
	return rangereviewpreference.RollingRangeReviewPreferenceWeight(6, true)
}
