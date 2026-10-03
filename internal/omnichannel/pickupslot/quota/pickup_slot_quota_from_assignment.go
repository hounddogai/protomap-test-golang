package quota

import (
	endlessaisleassignment "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/assignment"
)

func SummarizeEndlessAisleAssignmentsForQuota(items []*endlessaisleassignment.EndlessAisleAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DerivePickupSlotQuotasFromAssignment(items []*endlessaisleassignment.EndlessAisleAssignment) []*PickupSlotQuota {
	out := []*PickupSlotQuota{}
	for _, item := range items {
		derived := NewPickupSlotQuota(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankPickupSlotQuota(item *PickupSlotQuota) string {
	return endlessaisleassignment.EndlessAisleBundleBucket(item.AdjustedValue())
}
