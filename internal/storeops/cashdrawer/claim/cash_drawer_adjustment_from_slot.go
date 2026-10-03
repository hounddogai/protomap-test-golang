package claim

import (
	handoverledger "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/ledger"
)

func SummarizeHandoverSlotsForAdjustment(items []*handoverledger.HandoverSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCashDrawerAdjustmentsFromSlot(items []*handoverledger.HandoverSlot) []*CashDrawerAdjustment {
	out := []*CashDrawerAdjustment{}
	for _, item := range items {
		derived := NewCashDrawerAdjustment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankCashDrawerAdjustment(item *CashDrawerAdjustment) float64 {
	return handoverledger.HandoverVarianceWeight(9, true)
}
