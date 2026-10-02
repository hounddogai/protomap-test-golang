package exception

import (
	reconciliationbudget "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/budget"
)

func SummarizeReconciliationRequestsForException(items []*reconciliationbudget.ReconciliationRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveGlobalAccrualExceptionsFromRequest(items []*reconciliationbudget.ReconciliationRequest) []*GlobalAccrualException {
	out := []*GlobalAccrualException{}
	for _, item := range items {
		derived := NewGlobalAccrualException(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyGlobalAccrualException(item *GlobalAccrualException) float64 {
	return reconciliationbudget.ReconciliationBudgetWeight(6, true)
}
