package proposal

import (
	sellertiertarget "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/target"
)

func SummarizeSellerTierTargetsForNotice(items []*sellertiertarget.SellerTierTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveListingQualityNoticesFromTarget(items []*sellertiertarget.SellerTierTarget) []*ListingQualityNotice {
	out := []*ListingQualityNotice{}
	for _, item := range items {
		derived := NewListingQualityNotice(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceListingQualityNotice(item *ListingQualityNotice) string {
	return sellertiertarget.ClassifySellerTierTarget(item.MeasuredValue())
}
