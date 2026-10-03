package mapping

import (
	reconciliationplan "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/plan"
)

func SummarizeRegionalReconciliationAuditsForMapping(items []*reconciliationplan.RegionalReconciliationAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveSettlementMappingsFromAudit(items []*reconciliationplan.RegionalReconciliationAudit) []*SettlementMapping {
	out := []*SettlementMapping{}
	for _, item := range items {
		derived := NewSettlementMapping(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanSettlementMapping(item *SettlementMapping) float64 {
	return reconciliationplan.ReconciliationPlanWeight(1, true)
}
