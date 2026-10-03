package ledger

import (
	forecastrunbudget "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/budget"
)

func SummarizeForecastRunAllocationsForTemplate(items []*forecastrunbudget.ForecastRunAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveBatchedOrderProposalTemplatesFromAllocation(items []*forecastrunbudget.ForecastRunAllocation) []*BatchedOrderProposalTemplate {
	out := []*BatchedOrderProposalTemplate{}
	for _, item := range items {
		derived := NewBatchedOrderProposalTemplate(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyBatchedOrderProposalTemplate(item *BatchedOrderProposalTemplate) string {
	return forecastrunbudget.NormalizeForecastRunAllocationCode(item.Code)
}
