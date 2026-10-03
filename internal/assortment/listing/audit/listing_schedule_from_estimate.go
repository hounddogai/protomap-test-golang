package audit

import (
	planogramclaim "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/claim"
)

func SummarizePlanogramEstimatesForSchedule(items []*planogramclaim.PlanogramEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveListingSchedulesFromEstimate(items []*planogramclaim.PlanogramEstimate) []*ListingSchedule {
	out := []*ListingSchedule{}
	for _, item := range items {
		derived := NewListingSchedule(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchListingSchedule(item *ListingSchedule) string {
	return planogramclaim.NormalizePlanogramAgreementCode(item.Code)
}
