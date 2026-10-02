package remittanceforecast

import (
	reconciliationplan "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/plan"
)

func SummarizeReconciliationLedgersForBundle(items []*reconciliationplan.ReconciliationLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DerivePendingRemittanceBundlesFromLedger(items []*reconciliationplan.ReconciliationLedger) []*PendingRemittanceBundle {
	out := []*PendingRemittanceBundle{}
	for _, item := range items {
		derived := NewPendingRemittanceBundle(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettlePendingRemittanceBundle(item *PendingRemittanceBundle) string {
	return reconciliationplan.ClassifyRegionalReconciliationAudit(item.EffectiveValue())
}
