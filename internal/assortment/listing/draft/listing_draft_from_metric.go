package draft

import (
	listingadjustment "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/adjustment"
)

func SummarizeListingMetricsForDraft(items []*listingadjustment.ListingMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveListingDraftsFromMetric(items []*listingadjustment.ListingMetric) []*ListingDraft {
	out := []*ListingDraft{}
	for _, item := range items {
		derived := NewListingDraft(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveListingDraft(item *ListingDraft) float64 {
	return listingadjustment.ListingForecastWeight(2, true)
}
