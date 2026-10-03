package summary

import (
	reconciliationexception "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/exception"
)

func SummarizeReconciliationAuditsForSummary(items []*reconciliationexception.ReconciliationAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveJournalSummariesFromAudit(items []*reconciliationexception.ReconciliationAudit) []*JournalSummary {
	out := []*JournalSummary{}
	for _, item := range items {
		derived := NewJournalSummary(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyJournalSummary(item *JournalSummary) string {
	return reconciliationexception.ClassifyRollingReconciliationScore(item.NetVolume())
}
