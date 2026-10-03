package storeallocation

import (
	clickreserveestimate "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/estimate"
)

func SummarizeStrictClickReserveClaimsForAllocation(items []*clickreserveestimate.StrictClickReserveClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveAdaptiveShipFromStoreAllocationsFromClaim(items []*clickreserveestimate.StrictClickReserveClaim) []*AdaptiveShipFromStoreAllocation {
	out := []*AdaptiveShipFromStoreAllocation{}
	for _, item := range items {
		derived := NewAdaptiveShipFromStoreAllocation(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeAdaptiveShipFromStoreAllocation(item *AdaptiveShipFromStoreAllocation) string {
	return clickreserveestimate.ClassifyClickReserveEstimate(item.AdjustedExposure())
}
