package segment

import (
	facingbudget "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/budget"
)

func SummarizeFacingLedgersForBaseline(items []*facingbudget.FacingLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveListingBaselinesFromLedger(items []*facingbudget.FacingLedger) []*ListingBaseline {
	out := []*ListingBaseline{}
	for _, item := range items {
		derived := NewListingBaseline(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanListingBaseline(item *ListingBaseline) string {
	return facingbudget.NormalizeFacingBundleCode(item.Code)
}
