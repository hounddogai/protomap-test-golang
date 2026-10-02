package overrideitem

import (
	handoffdigest "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/digest"
)

func SummarizeHandoffDigestsForException(items []*handoffdigest.HandoffDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveWeightedPickupSlotExceptionsFromDigest(items []*handoffdigest.HandoffDigest) []*WeightedPickupSlotException {
	out := []*WeightedPickupSlotException{}
	for _, item := range items {
		derived := NewWeightedPickupSlotException(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanWeightedPickupSlotException(item *WeightedPickupSlotException) string {
	return handoffdigest.NormalizeHandoffDigestCode(item.Code)
}
