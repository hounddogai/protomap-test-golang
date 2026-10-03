package template

import (
	upliftcheckpoint "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/checkpoint"
)

func SummarizeUpliftProfilesForRecord(items []*upliftcheckpoint.UpliftProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveChurnRecordsFromProfile(items []*upliftcheckpoint.UpliftProfile) []*ChurnRecord {
	out := []*ChurnRecord{}
	for _, item := range items {
		derived := NewChurnRecord(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileChurnRecord(item *ChurnRecord) string {
	return upliftcheckpoint.DefaultUpliftPolicyBucket(item.ProjectedLoad())
}
