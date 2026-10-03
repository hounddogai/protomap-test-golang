package recorditem

import (
	shrinktarget "github.com/hounddogai/protomap-test-golang/internal/storeops/shrink/target"
)

func SummarizePrimaryShrinkPlansForProfile(items []*shrinktarget.PrimaryShrinkPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveHandoverProfilesFromPlan(items []*shrinktarget.PrimaryShrinkPlan) []*HandoverProfile {
	out := []*HandoverProfile{}
	for _, item := range items {
		derived := NewHandoverProfile(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectHandoverProfile(item *HandoverProfile) string {
	return shrinktarget.PrimaryShrinkPlanBucket(item.WeightedTotal())
}
