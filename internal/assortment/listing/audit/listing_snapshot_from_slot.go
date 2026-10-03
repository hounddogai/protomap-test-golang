package audit

import (
	facingslot "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/slot"
)

func SummarizeFacingSlotsForSnapshot(items []*facingslot.FacingSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveListingSnapshotsFromSlot(items []*facingslot.FacingSlot) []*ListingSnapshot {
	out := []*ListingSnapshot{}
	for _, item := range items {
		derived := NewListingSnapshot(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitListingSnapshot(item *ListingSnapshot) float64 {
	return facingslot.FacingSlotWeight(6, true)
}
