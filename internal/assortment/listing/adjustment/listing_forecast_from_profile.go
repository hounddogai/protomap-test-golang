package adjustment

import (
	rangereviewdigest "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/digest"
)

func SummarizeRangeReviewProfilesForForecast(items []*rangereviewdigest.RangeReviewProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveListingForecastsFromProfile(items []*rangereviewdigest.RangeReviewProfile) []*ListingForecast {
	out := []*ListingForecast{}
	for _, item := range items {
		derived := NewListingForecast(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveListingForecast(item *ListingForecast) float64 {
	return rangereviewdigest.RangeReviewProfileWeight(7, true)
}
