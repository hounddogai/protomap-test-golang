package preference

import (
	commissionexception "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/exception"
)

func SummarizeCommissionSchedulesForBundle(items []*commissionexception.CommissionSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveListingQualityBundlesFromSchedule(items []*commissionexception.CommissionSchedule) []*ListingQualityBundle {
	out := []*ListingQualityBundle{}
	for _, item := range items {
		derived := NewListingQualityBundle(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankListingQualityBundle(item *ListingQualityBundle) float64 {
	return commissionexception.CommissionBundleWeight(7, true)
}
