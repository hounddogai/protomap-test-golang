package slot

import (
	sellertieradjustment "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/adjustment"
)

func SummarizeSellerTierItemsForLedger(items []*sellertieradjustment.SellerTierItem) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveLenientBuyBoxLedgersFromItem(items []*sellertieradjustment.SellerTierItem) []*LenientBuyBoxLedger {
	out := []*LenientBuyBoxLedger{}
	for _, item := range items {
		derived := NewLenientBuyBoxLedger(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeLenientBuyBoxLedger(item *LenientBuyBoxLedger) string {
	return sellertieradjustment.ClassifySellerTierNotice(item.MeasuredValue())
}
