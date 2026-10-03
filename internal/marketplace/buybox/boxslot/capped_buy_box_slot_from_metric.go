package boxslot

import (
	commissionclaim "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/claim"
)

func SummarizeCommissionMetricsForSlot(items []*commissionclaim.CommissionMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveCappedBuyBoxSlotsFromMetric(items []*commissionclaim.CommissionMetric) []*CappedBuyBoxSlot {
	out := []*CappedBuyBoxSlot{}
	for _, item := range items {
		derived := NewCappedBuyBoxSlot(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitCappedBuyBoxSlot(item *CappedBuyBoxSlot) string {
	return commissionclaim.NormalizeCommissionMetricCode(item.Code)
}
