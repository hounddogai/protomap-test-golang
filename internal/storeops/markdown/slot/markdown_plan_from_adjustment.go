package slot

import (
	cashdraweradjustment "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/adjustment"
)

func SummarizeDefaultCashDrawerAdjustmentsForPlan(items []*cashdraweradjustment.DefaultCashDrawerAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveMarkdownPlansFromAdjustment(items []*cashdraweradjustment.DefaultCashDrawerAdjustment) []*MarkdownPlan {
	out := []*MarkdownPlan{}
	for _, item := range items {
		derived := NewMarkdownPlan(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateMarkdownPlan(item *MarkdownPlan) string {
	return cashdraweradjustment.NormalizeDefaultCashDrawerAdjustmentCode(item.Code)
}
