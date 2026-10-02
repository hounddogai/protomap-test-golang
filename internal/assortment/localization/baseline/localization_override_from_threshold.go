package baseline

import (
	listingaudit "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/audit"
)

func SummarizeListingThresholdsForOverride(items []*listingaudit.ListingThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveLocalizationOverridesFromThreshold(items []*listingaudit.ListingThreshold) []*LocalizationOverride {
	out := []*LocalizationOverride{}
	for _, item := range items {
		derived := NewLocalizationOverride(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectLocalizationOverride(item *LocalizationOverride) float64 {
	return listingaudit.ListingSnapshotWeight(9, true)
}
