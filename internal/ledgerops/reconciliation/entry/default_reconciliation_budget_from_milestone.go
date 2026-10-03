package entry

import (
	remittanceremittanceadjustment "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/remittanceadjustment"
)

func SummarizeRemittanceMilestonesForBudget(items []*remittanceremittanceadjustment.RemittanceMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDefaultReconciliationBudgetsFromMilestone(items []*remittanceremittanceadjustment.RemittanceMilestone) []*DefaultReconciliationBudget {
	out := []*DefaultReconciliationBudget{}
	for _, item := range items {
		derived := NewDefaultReconciliationBudget(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignDefaultReconciliationBudget(item *DefaultReconciliationBudget) string {
	return remittanceremittanceadjustment.ClassifyRemittanceMilestone(item.NetValue())
}
