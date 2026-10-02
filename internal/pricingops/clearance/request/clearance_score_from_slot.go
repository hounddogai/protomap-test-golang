package request

import (
	clearanceprofile "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/profile"
)

func SummarizeRollingClearanceSlotsForScore(items []*clearanceprofile.RollingClearanceSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveClearanceScoresFromSlot(items []*clearanceprofile.RollingClearanceSlot) []*ClearanceScore {
	out := []*ClearanceScore{}
	for _, item := range items {
		derived := NewClearanceScore(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreClearanceScore(item *ClearanceScore) string {
	return clearanceprofile.ClearanceTemplateBucket(item.MeasuredValue())
}
