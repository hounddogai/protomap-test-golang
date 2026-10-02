package recorditem

import (
	handoveroverrideitem "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/overrideitem"
)

func SummarizeHandoverCheckpointsForBudget(items []*handoveroverrideitem.HandoverCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveCashDrawerBudgetsFromCheckpoint(items []*handoveroverrideitem.HandoverCheckpoint) []*CashDrawerBudget {
	out := []*CashDrawerBudget{}
	for _, item := range items {
		derived := NewCashDrawerBudget(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchCashDrawerBudget(item *CashDrawerBudget) string {
	return handoveroverrideitem.ClassifyCappedHandoverOverride(item.MeasuredValue())
}
