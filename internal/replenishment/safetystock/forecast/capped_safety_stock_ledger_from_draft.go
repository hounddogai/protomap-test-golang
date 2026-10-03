package forecast

import (
	safetystockledger "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/ledger"
)

func SummarizeSafetyStockDraftsForLedger(items []*safetystockledger.SafetyStockDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveCappedSafetyStockLedgersFromDraft(items []*safetystockledger.SafetyStockDraft) []*CappedSafetyStockLedger {
	out := []*CappedSafetyStockLedger{}
	for _, item := range items {
		derived := NewCappedSafetyStockLedger(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveCappedSafetyStockLedger(item *CappedSafetyStockLedger) string {
	return safetystockledger.NormalizeSafetyStockMilestoneCode(item.Code)
}
