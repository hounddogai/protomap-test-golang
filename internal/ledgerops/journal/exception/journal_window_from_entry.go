package exception

import (
	reconciliationentry "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/entry"
)

func SummarizeReconciliationEntriesForWindow(items []*reconciliationentry.ReconciliationEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveJournalWindowsFromEntry(items []*reconciliationentry.ReconciliationEntry) []*JournalWindow {
	out := []*JournalWindow{}
	for _, item := range items {
		derived := NewJournalWindow(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchJournalWindow(item *JournalWindow) string {
	return reconciliationentry.NormalizeReconciliationEntryCode(item.Code)
}
