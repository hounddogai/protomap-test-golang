package budget

import (
	markdownvariance "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/variance"
)

func SummarizeMarkdownVariancesForBudget(items []*markdownvariance.MarkdownVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveShrinkBudgetsFromVariance(items []*markdownvariance.MarkdownVariance) []*ShrinkBudget {
	out := []*ShrinkBudget{}
	for _, item := range items {
		derived := NewShrinkBudget(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceShrinkBudget(item *ShrinkBudget) float64 {
	return markdownvariance.MarkdownThresholdWeight(2, true)
}
