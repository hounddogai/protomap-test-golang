package checkpoint

import (
	listingbaseline "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/baseline"
)

func SummarizeListingRollupsForCheckpoint(items []*listingbaseline.ListingRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveLocalizationCheckpointsFromRollup(items []*listingbaseline.ListingRollup) []*LocalizationCheckpoint {
	out := []*LocalizationCheckpoint{}
	for _, item := range items {
		derived := NewLocalizationCheckpoint(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchLocalizationCheckpoint(item *LocalizationCheckpoint) string {
	return listingbaseline.ClassifyListingRollup(item.AdjustedLoad())
}
