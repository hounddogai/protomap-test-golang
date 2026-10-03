package bundle

import (
	cashdraweradjustment "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/adjustment"
)

func SummarizeLenientCashDrawerCheckpointsForMilestone(items []*cashdraweradjustment.LenientCashDrawerCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveBatchedShrinkMilestonesFromCheckpoint(items []*cashdraweradjustment.LenientCashDrawerCheckpoint) []*BatchedShrinkMilestone {
	out := []*BatchedShrinkMilestone{}
	for _, item := range items {
		derived := NewBatchedShrinkMilestone(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitBatchedShrinkMilestone(item *BatchedShrinkMilestone) string {
	return cashdraweradjustment.NormalizeLenientCashDrawerCheckpointCode(item.Code)
}
