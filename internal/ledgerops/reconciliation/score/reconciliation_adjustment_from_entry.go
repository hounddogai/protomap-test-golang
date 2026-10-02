package score

import (
	settlementrequest "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/request"
)

func SummarizeSettlementEntriesForAdjustment(items []*settlementrequest.SettlementEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveReconciliationAdjustmentsFromEntry(items []*settlementrequest.SettlementEntry) []*ReconciliationAdjustment {
	out := []*ReconciliationAdjustment{}
	for _, item := range items {
		derived := NewReconciliationAdjustment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyReconciliationAdjustmentExtra(item *ReconciliationAdjustment) float64 {
	return settlementrequest.SettlementRecordWeight(5, true)
}
