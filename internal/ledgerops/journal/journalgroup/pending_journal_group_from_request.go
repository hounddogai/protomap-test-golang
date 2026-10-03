package journalgroup

import (
	reconciliationbudget "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/budget"
)

func SummarizeReconciliationRequestsForGroup(items []*reconciliationbudget.ReconciliationRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DerivePendingJournalGroupsFromRequest(items []*reconciliationbudget.ReconciliationRequest) []*PendingJournalGroup {
	out := []*PendingJournalGroup{}
	for _, item := range items {
		derived := NewPendingJournalGroup(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectPendingJournalGroup(item *PendingJournalGroup) string {
	return reconciliationbudget.NormalizeReconciliationDraftCode(item.Code)
}
