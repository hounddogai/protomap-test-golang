package baseline

import (
	listingsegment "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/segment"
)

func SummarizeListingBaselinesForBaseline(items []*listingsegment.ListingBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveStrictListingBaselinesFromBaseline(items []*listingsegment.ListingBaseline) []*StrictListingBaseline {
	out := []*StrictListingBaseline{}
	for _, item := range items {
		derived := NewStrictListingBaseline(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateStrictListingBaseline(item *StrictListingBaseline) string {
	return listingsegment.ClassifyListingBaseline(item.AdjustedExposure())
}
