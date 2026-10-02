package assignment

import (
	pricezoneclaim "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/claim"
)

func SummarizePriceZoneProposalsForVariance(items []*pricezoneclaim.PriceZoneProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveScheduledPriceZoneVariancesFromProposal(items []*pricezoneclaim.PriceZoneProposal) []*ScheduledPriceZoneVariance {
	out := []*ScheduledPriceZoneVariance{}
	for _, item := range items {
		derived := NewScheduledPriceZoneVariance(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeScheduledPriceZoneVariance(item *ScheduledPriceZoneVariance) string {
	return pricezoneclaim.ClassifyAdaptivePriceZoneAdjustment(item.MeasuredValue())
}
