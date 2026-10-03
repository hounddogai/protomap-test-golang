package budget

import (
	appointmenttier "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/tier"
)

func SummarizeRegionalAppointmentTiersForTier(items []*appointmenttier.RegionalAppointmentTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveRegionalLookbookTiersFromTier(items []*appointmenttier.RegionalAppointmentTier) []*RegionalLookbookTier {
	out := []*RegionalLookbookTier{}
	for _, item := range items {
		derived := NewRegionalLookbookTier(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateRegionalLookbookTier(item *RegionalLookbookTier) string {
	return appointmenttier.NormalizeRegionalAppointmentTierCode(item.Code)
}
