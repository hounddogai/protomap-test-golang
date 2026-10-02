package request

import (
	reconciliationbaseline "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/baseline"
)

func SummarizeReconciliationBaselinesForRequest(items []*reconciliationbaseline.ReconciliationBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveVarianceRequestsFromBaseline(items []*reconciliationbaseline.ReconciliationBaseline) []*VarianceRequest {
	out := []*VarianceRequest{}
	for _, item := range items {
		derived := NewVarianceRequest(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignVarianceRequest(item *VarianceRequest) float64 {
	return reconciliationbaseline.ReconciliationQuotaWeight(2, true)
}
