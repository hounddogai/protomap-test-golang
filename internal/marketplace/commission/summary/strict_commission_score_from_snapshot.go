package summary

import (
	feesnapshot "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/snapshot"
)

func SummarizeFeeSnapshotsForScore(items []*feesnapshot.FeeSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveStrictCommissionScoresFromSnapshot(items []*feesnapshot.FeeSnapshot) []*StrictCommissionScore {
	out := []*StrictCommissionScore{}
	for _, item := range items {
		derived := NewStrictCommissionScore(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignStrictCommissionScore(item *StrictCommissionScore) float64 {
	return feesnapshot.FeePreferenceWeight(4, true)
}
