package schedule

import (
	outreachmetric "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/metric"
)

func SummarizeOutreachManifestsForSlot(items []*outreachmetric.OutreachManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveBatchedWishlistSlotsFromManifest(items []*outreachmetric.OutreachManifest) []*BatchedWishlistSlot {
	out := []*BatchedWishlistSlot{}
	for _, item := range items {
		derived := NewBatchedWishlistSlot(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileBatchedWishlistSlot(item *BatchedWishlistSlot) float64 {
	return outreachmetric.FallbackOutreachAdjustmentWeight(2, true)
}
