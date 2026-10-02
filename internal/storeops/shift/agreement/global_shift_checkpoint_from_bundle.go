package agreement

import (
	shrinkbundle "github.com/hounddogai/protomap-test-golang/internal/storeops/shrink/bundle"
)

func SummarizeShrinkBundlesForCheckpoint(items []*shrinkbundle.ShrinkBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveGlobalShiftCheckpointsFromBundle(items []*shrinkbundle.ShrinkBundle) []*GlobalShiftCheckpoint {
	out := []*GlobalShiftCheckpoint{}
	for _, item := range items {
		derived := NewGlobalShiftCheckpoint(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreGlobalShiftCheckpoint(item *GlobalShiftCheckpoint) float64 {
	return shrinkbundle.BatchedShrinkMilestoneWeight(2, true)
}
