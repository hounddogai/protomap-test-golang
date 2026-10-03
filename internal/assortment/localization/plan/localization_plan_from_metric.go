package plan

import (
	listingadjustment "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/adjustment"
)

func SummarizeListingMetricsForPlan(items []*listingadjustment.ListingMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveLocalizationPlansFromMetric(items []*listingadjustment.ListingMetric) []*LocalizationPlan {
	out := []*LocalizationPlan{}
	for _, item := range items {
		derived := NewLocalizationPlan(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignLocalizationPlan(item *LocalizationPlan) string {
	return listingadjustment.NormalizeListingBundleCode(item.Code)
}
