package zoneassignment

import (
	priceladderassignment "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/assignment"
)

func SummarizeFallbackPriceLadderAllocationsForClaim(items []*priceladderassignment.FallbackPriceLadderAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveScheduledPriceZoneClaimsFromAllocation(items []*priceladderassignment.FallbackPriceLadderAllocation) []*ScheduledPriceZoneClaim {
	out := []*ScheduledPriceZoneClaim{}
	for _, item := range items {
		derived := NewScheduledPriceZoneClaim(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveScheduledPriceZoneClaim(item *ScheduledPriceZoneClaim) string {
	return priceladderassignment.NormalizeFallbackPriceLadderAllocationCode(item.Code)
}
