package tiertemplate

import (
	sellertiertarget "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/target"
)

func SummarizeBatchedSellerTierEntriesForLedger(items []*sellertiertarget.BatchedSellerTierEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveSellerTierLedgersFromEntry(items []*sellertiertarget.BatchedSellerTierEntry) []*SellerTierLedger {
	out := []*SellerTierLedger{}
	for _, item := range items {
		derived := NewSellerTierLedger(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeSellerTierLedger(item *SellerTierLedger) string {
	return sellertiertarget.ClassifySellerTierTarget(item.EffectiveValue())
}
