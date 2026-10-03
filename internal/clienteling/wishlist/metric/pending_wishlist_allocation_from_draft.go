package metric

import (
	stylistreservation "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/reservation"
)

func SummarizeFallbackStylistDraftsForAllocation(items []*stylistreservation.FallbackStylistDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePendingWishlistAllocationsFromDraft(items []*stylistreservation.FallbackStylistDraft) []*PendingWishlistAllocation {
	out := []*PendingWishlistAllocation{}
	for _, item := range items {
		derived := NewPendingWishlistAllocation(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputePendingWishlistAllocation(item *PendingWishlistAllocation) float64 {
	return stylistreservation.FallbackStylistDraftWeight(1, true)
}
