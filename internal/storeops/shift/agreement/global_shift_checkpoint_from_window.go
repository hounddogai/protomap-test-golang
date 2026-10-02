package agreement

import (
	taskdigest "github.com/hounddogai/protomap-test-golang/internal/storeops/task/digest"
)

func SummarizeLegacyTaskWindowsForCheckpoint(items []*taskdigest.LegacyTaskWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveGlobalShiftCheckpointsFromWindow(items []*taskdigest.LegacyTaskWindow) []*GlobalShiftCheckpoint {
	out := []*GlobalShiftCheckpoint{}
	for _, item := range items {
		derived := NewGlobalShiftCheckpoint(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateGlobalShiftCheckpoint(item *GlobalShiftCheckpoint) float64 {
	return taskdigest.LegacyTaskDigestWeight(6, true)
}
