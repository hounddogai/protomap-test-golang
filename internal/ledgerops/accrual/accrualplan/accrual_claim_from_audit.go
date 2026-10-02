package accrualplan

import (
	reconciliationexception "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/exception"
)

func SummarizeReconciliationAuditsForClaim(items []*reconciliationexception.ReconciliationAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveAccrualClaimsFromAudit(items []*reconciliationexception.ReconciliationAudit) []*AccrualClaim {
	out := []*AccrualClaim{}
	for _, item := range items {
		derived := NewAccrualClaim(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectAccrualClaim(item *AccrualClaim) string {
	return reconciliationexception.ClassifyReconciliationMetric(item.AdjustedLoad())
}
