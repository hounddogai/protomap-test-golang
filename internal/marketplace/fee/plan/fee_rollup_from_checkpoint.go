package plan

import (
	listingqualityrequest "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/request"
)

func SummarizeListingQualityCheckpointsForRollup(items []*listingqualityrequest.ListingQualityCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveFeeRollupsFromCheckpoint(items []*listingqualityrequest.ListingQualityCheckpoint) []*FeeRollup {
	out := []*FeeRollup{}
	for _, item := range items {
		derived := NewFeeRollup(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleFeeRollup(item *FeeRollup) string {
	return listingqualityrequest.NormalizeListingQualityRequestCode(item.Code)
}
