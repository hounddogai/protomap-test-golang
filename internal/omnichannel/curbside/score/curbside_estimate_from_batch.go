package score

import (
	pickupslotthreshold "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/threshold"
)

func SummarizePickupSlotBatchesForEstimate(items []*pickupslotthreshold.PickupSlotBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveCurbsideEstimatesFromBatch(items []*pickupslotthreshold.PickupSlotBatch) []*CurbsideEstimate {
	out := []*CurbsideEstimate{}
	for _, item := range items {
		derived := NewCurbsideEstimate(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeCurbsideEstimate(item *CurbsideEstimate) string {
	return pickupslotthreshold.PickupSlotBatchBucket(item.ProjectedExposure())
}
