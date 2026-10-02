package proposalgroup

import (
	safetystockcycle "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/cycle"
)

func SummarizeSafetyStockNoticesForNotice(items []*safetystockcycle.SafetyStockNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDefaultOrderProposalNoticesFromNotice(items []*safetystockcycle.SafetyStockNotice) []*DefaultOrderProposalNotice {
	out := []*DefaultOrderProposalNotice{}
	for _, item := range items {
		derived := NewDefaultOrderProposalNotice(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanDefaultOrderProposalNotice(item *DefaultOrderProposalNotice) string {
	return safetystockcycle.ClassifySafetyStockException(item.ProjectedExposure())
}
