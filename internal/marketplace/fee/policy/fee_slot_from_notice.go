package policy

import (
	sellertieradjustment "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/adjustment"
)

func SummarizeSellerTierNoticesForSlot(items []*sellertieradjustment.SellerTierNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveFeeSlotsFromNotice(items []*sellertieradjustment.SellerTierNotice) []*FeeSlot {
	out := []*FeeSlot{}
	for _, item := range items {
		derived := NewFeeSlot(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveFeeSlot(item *FeeSlot) string {
	return sellertieradjustment.ClassifySellerTierNotice(item.EffectiveValue())
}
