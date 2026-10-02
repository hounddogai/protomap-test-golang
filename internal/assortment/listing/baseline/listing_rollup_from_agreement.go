package baseline

import (
	planogramsummary "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/summary"
)

func SummarizeLenientPlanogramAgreementsForRollup(items []*planogramsummary.LenientPlanogramAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveListingRollupsFromAgreement(items []*planogramsummary.LenientPlanogramAgreement) []*ListingRollup {
	out := []*ListingRollup{}
	for _, item := range items {
		derived := NewListingRollup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchListingRollup(item *ListingRollup) float64 {
	return planogramsummary.PlanogramExceptionWeight(6, true)
}
