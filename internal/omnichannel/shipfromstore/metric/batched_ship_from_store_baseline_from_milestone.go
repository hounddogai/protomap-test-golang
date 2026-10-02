package metric

import (
	handoffmilestone "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/milestone"
)

func SummarizeHandoffMilestonesForBaseline(items []*handoffmilestone.HandoffMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveBatchedShipFromStoreBaselinesFromMilestone(items []*handoffmilestone.HandoffMilestone) []*BatchedShipFromStoreBaseline {
	out := []*BatchedShipFromStoreBaseline{}
	for _, item := range items {
		derived := NewBatchedShipFromStoreBaseline(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignBatchedShipFromStoreBaseline(item *BatchedShipFromStoreBaseline) float64 {
	return handoffmilestone.HandoffMilestoneWeight(5, true)
}
