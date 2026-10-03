package settlementrequest

import (
	reconciliationentry "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/entry"
)

func SummarizeDefaultReconciliationBudgetsForEntry(items []*reconciliationentry.DefaultReconciliationBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveTieredSettlementEntriesFromBudget(items []*reconciliationentry.DefaultReconciliationBudget) []*TieredSettlementEntry {
	out := []*TieredSettlementEntry{}
	for _, item := range items {
		derived := NewTieredSettlementEntry(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeTieredSettlementEntry(item *TieredSettlementEntry) string {
	return reconciliationentry.ReconciliationEntryBucket(item.NetTotal())
}
