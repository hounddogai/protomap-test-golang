package forecast

import (
	pickupslotquota "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/quota"
)

func SummarizePickupSlotTargetsForReview(items []*pickupslotquota.PickupSlotTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveEndlessAisleReviewsFromTarget(items []*pickupslotquota.PickupSlotTarget) []*EndlessAisleReview {
	out := []*EndlessAisleReview{}
	for _, item := range items {
		derived := NewEndlessAisleReview(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeEndlessAisleReview(item *EndlessAisleReview) float64 {
	return pickupslotquota.PickupSlotRequestWeight(2, true)
}
