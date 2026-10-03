package budget

import (
	handoffmilestone "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/milestone"
)

func SummarizeDefaultHandoffExceptionsForSegment(items []*handoffmilestone.DefaultHandoffException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePrimaryPickupSlotSegmentsFromException(items []*handoffmilestone.DefaultHandoffException) []*PrimaryPickupSlotSegment {
	out := []*PrimaryPickupSlotSegment{}
	for _, item := range items {
		derived := NewPrimaryPickupSlotSegment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScorePrimaryPickupSlotSegment(item *PrimaryPickupSlotSegment) float64 {
	return handoffmilestone.HandoffMilestoneWeight(5, true)
}
