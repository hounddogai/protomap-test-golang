package adjustment

import (
	listingbaseline "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/baseline"
)

func SummarizeStrictListingBaselinesForAdjustment(items []*listingbaseline.StrictListingBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DerivePlanogramAdjustmentsFromBaseline(items []*listingbaseline.StrictListingBaseline) []*PlanogramAdjustment {
	out := []*PlanogramAdjustment{}
	for _, item := range items {
		derived := NewPlanogramAdjustment(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolvePlanogramAdjustment(item *PlanogramAdjustment) string {
	return listingbaseline.NormalizeStrictListingBaselineCode(item.Code)
}
