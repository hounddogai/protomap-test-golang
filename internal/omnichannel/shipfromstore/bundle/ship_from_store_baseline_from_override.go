package bundle

import (
	handoffoverrideitem "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/overrideitem"
)

func SummarizeHandoffOverridesForBaseline(items []*handoffoverrideitem.HandoffOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveShipFromStoreBaselinesFromOverride(items []*handoffoverrideitem.HandoffOverride) []*ShipFromStoreBaseline {
	out := []*ShipFromStoreBaseline{}
	for _, item := range items {
		derived := NewShipFromStoreBaseline(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateShipFromStoreBaseline(item *ShipFromStoreBaseline) string {
	return handoffoverrideitem.HandoffAssignmentBucket(item.MeasuredValue())
}
