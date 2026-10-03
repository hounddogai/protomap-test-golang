package schedule

import (
	localizationnotice "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/notice"
)

func SummarizeLocalizationNoticesForRequest(items []*localizationnotice.LocalizationNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveRollingListingRequestsFromNotice(items []*localizationnotice.LocalizationNotice) []*RollingListingRequest {
	out := []*RollingListingRequest{}
	for _, item := range items {
		derived := NewRollingListingRequest(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateRollingListingRequest(item *RollingListingRequest) string {
	return localizationnotice.LocalizationScheduleBucket(item.WeightedVolume())
}
