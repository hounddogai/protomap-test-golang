package notice

import (
	listingrequest "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/request"
)

func SummarizeRegionalListingRequestsForSchedule(items []*listingrequest.RegionalListingRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveLocalizationSchedulesFromRequest(items []*listingrequest.RegionalListingRequest) []*LocalizationSchedule {
	out := []*LocalizationSchedule{}
	for _, item := range items {
		derived := NewLocalizationSchedule(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectLocalizationSchedule(item *LocalizationSchedule) float64 {
	return listingrequest.ListingVarianceWeight(3, true)
}
