package entry

import (
	shrinkpreference "github.com/hounddogai/protomap-test-golang/internal/storeops/shrink/preference"
)

func SummarizeShrinkMilestonesForEntry(items []*shrinkpreference.ShrinkMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveHandoverEntriesFromMilestone(items []*shrinkpreference.ShrinkMilestone) []*HandoverEntry {
	out := []*HandoverEntry{}
	for _, item := range items {
		derived := NewHandoverEntry(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeHandoverEntry(item *HandoverEntry) string {
	return shrinkpreference.ShrinkPreferenceBucket(item.NetExposure())
}
