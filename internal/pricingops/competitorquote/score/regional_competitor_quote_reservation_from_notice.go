package score

import (
	clearanceclearancepolicy "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/clearancepolicy"
)

func SummarizeClearanceNoticesForReservation(items []*clearanceclearancepolicy.ClearanceNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveRegionalCompetitorQuoteReservationsFromNotice(items []*clearanceclearancepolicy.ClearanceNotice) []*RegionalCompetitorQuoteReservation {
	out := []*RegionalCompetitorQuoteReservation{}
	for _, item := range items {
		derived := NewRegionalCompetitorQuoteReservation(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignRegionalCompetitorQuoteReservation(item *RegionalCompetitorQuoteReservation) string {
	return clearanceclearancepolicy.ClassifyClearanceNotice(item.ProjectedExposure())
}
