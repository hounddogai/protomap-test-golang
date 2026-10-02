package variance

import (
	listingsnapshot "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/snapshot"
)

func SummarizeListingTiersForProfile(items []*listingsnapshot.ListingTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DerivePrimaryDelistingProfilesFromTier(items []*listingsnapshot.ListingTier) []*PrimaryDelistingProfile {
	out := []*PrimaryDelistingProfile{}
	for _, item := range items {
		derived := NewPrimaryDelistingProfile(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitPrimaryDelistingProfile(item *PrimaryDelistingProfile) string {
	return listingsnapshot.WeightedListingRecordBucket(item.WeightedVolume())
}
