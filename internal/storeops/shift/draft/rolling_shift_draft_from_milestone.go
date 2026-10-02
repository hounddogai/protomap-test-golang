package draft

import (
	shiftagreement "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/agreement"
)

func SummarizeDefaultShiftMilestonesForDraft(items []*shiftagreement.DefaultShiftMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveRollingShiftDraftsFromMilestone(items []*shiftagreement.DefaultShiftMilestone) []*RollingShiftDraft {
	out := []*RollingShiftDraft{}
	for _, item := range items {
		derived := NewRollingShiftDraft(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeRollingShiftDraft(item *RollingShiftDraft) string {
	return shiftagreement.ShiftTierBucket(item.ProjectedValue())
}
