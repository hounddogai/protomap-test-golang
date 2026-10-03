package variance

import (
	handoverledger "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/ledger"
)

func SummarizeHandoverLedgersForThreshold(items []*handoverledger.HandoverLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveMarkdownThresholdsFromLedger(items []*handoverledger.HandoverLedger) []*MarkdownThreshold {
	out := []*MarkdownThreshold{}
	for _, item := range items {
		derived := NewMarkdownThreshold(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveMarkdownThreshold(item *MarkdownThreshold) float64 {
	return handoverledger.HandoverVarianceWeight(3, true)
}
