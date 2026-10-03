package request

import (
	listingqualityoverrideitem "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/overrideitem"
)

func SummarizeListingQualityTiersForCheckpoint(items []*listingqualityoverrideitem.ListingQualityTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveListingQualityCheckpointsFromTier(items []*listingqualityoverrideitem.ListingQualityTier) []*ListingQualityCheckpoint {
	out := []*ListingQualityCheckpoint{}
	for _, item := range items {
		derived := NewListingQualityCheckpoint(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyListingQualityCheckpointExtra(item *ListingQualityCheckpoint) string {
	return listingqualityoverrideitem.ClassifyListingQualityOverride(item.NetValue())
}
