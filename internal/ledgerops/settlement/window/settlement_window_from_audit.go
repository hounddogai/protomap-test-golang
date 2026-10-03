package window

import (
	reconciliationexception "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/exception"
)

func SummarizeReconciliationAuditsForWindow(items []*reconciliationexception.ReconciliationAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveSettlementWindowsFromAudit(items []*reconciliationexception.ReconciliationAudit) []*SettlementWindow {
	out := []*SettlementWindow{}
	for _, item := range items {
		derived := NewSettlementWindow(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeSettlementWindow(item *SettlementWindow) string {
	return reconciliationexception.LegacyReconciliationScoreBucket(item.AdjustedTotal())
}
