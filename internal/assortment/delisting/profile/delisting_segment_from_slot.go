package profile

import (
	facingslot "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/slot"
)

func SummarizeFacingSlotsForSegment(items []*facingslot.FacingSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveDelistingSegmentsFromSlot(items []*facingslot.FacingSlot) []*DelistingSegment {
	out := []*DelistingSegment{}
	for _, item := range items {
		derived := NewDelistingSegment(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveDelistingSegment(item *DelistingSegment) float64 {
	return facingslot.FacingSlotWeight(1, true)
}
