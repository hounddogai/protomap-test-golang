package tier

import (
	stylistsummary "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/summary"
)

func SummarizeStylistAllocationsForTier(items []*stylistsummary.StylistAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveRegionalAppointmentTiersFromAllocation(items []*stylistsummary.StylistAllocation) []*RegionalAppointmentTier {
	out := []*RegionalAppointmentTier{}
	for _, item := range items {
		derived := NewRegionalAppointmentTier(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeRegionalAppointmentTier(item *RegionalAppointmentTier) string {
	return stylistsummary.ClassifyStrictStylistSummary(item.WeightedTotal())
}
