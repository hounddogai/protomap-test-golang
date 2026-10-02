package mapping

import (
	listingsegment "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/segment"
)

func SummarizeListingWindowsForMapping(items []*listingsegment.ListingWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveLocalizationMappingsFromWindow(items []*listingsegment.ListingWindow) []*LocalizationMapping {
	out := []*LocalizationMapping{}
	for _, item := range items {
		derived := NewLocalizationMapping(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeLocalizationMapping(item *LocalizationMapping) string {
	return listingsegment.NormalizeListingWindowCode(item.Code)
}
