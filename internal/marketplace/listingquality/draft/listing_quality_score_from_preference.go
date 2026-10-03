package draft

import (
	feesnapshot "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/snapshot"
)

func SummarizeFeePreferencesForScore(items []*feesnapshot.FeePreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveListingQualityScoresFromPreference(items []*feesnapshot.FeePreference) []*ListingQualityScore {
	out := []*ListingQualityScore{}
	for _, item := range items {
		derived := NewListingQualityScore(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeListingQualityScore(item *ListingQualityScore) float64 {
	return feesnapshot.FeePreferenceWeight(9, true)
}
