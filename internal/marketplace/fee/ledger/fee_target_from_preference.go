package ledger

import (
	feesnapshot "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/snapshot"
)

func SummarizeFeePreferencesForTarget(items []*feesnapshot.FeePreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveFeeTargetsFromPreference(items []*feesnapshot.FeePreference) []*FeeTarget {
	out := []*FeeTarget{}
	for _, item := range items {
		derived := NewFeeTarget(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeFeeTarget(item *FeeTarget) float64 {
	return feesnapshot.FeePreferenceWeight(7, true)
}
