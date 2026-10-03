package budget

import (
	transfernotice "github.com/hounddogai/protomap-test-golang/internal/replenishment/transfer/notice"
)

func SummarizeTransferAllocationsForBudget(items []*transfernotice.TransferAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveForecastRunBudgetsFromAllocation(items []*transfernotice.TransferAllocation) []*ForecastRunBudget {
	out := []*ForecastRunBudget{}
	for _, item := range items {
		derived := NewForecastRunBudget(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateForecastRunBudget(item *ForecastRunBudget) string {
	return transfernotice.NormalizeTransferNoticeCode(item.Code)
}
