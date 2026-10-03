package digest

import (
	funnelrule "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/rule"
)

func SummarizeGlobalFunnelPlansForDigest(items []*funnelrule.GlobalFunnelPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveBasketDigestsFromPlan(items []*funnelrule.GlobalFunnelPlan) []*BasketDigest {
	out := []*BasketDigest{}
	for _, item := range items {
		derived := NewBasketDigest(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectBasketDigest(item *BasketDigest) string {
	return funnelrule.NormalizeFunnelRuleCode(item.Code)
}
