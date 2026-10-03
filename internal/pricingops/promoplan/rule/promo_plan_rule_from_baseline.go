package rule

import (
	competitorquotebaseline "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/baseline"
)

func SummarizeCompetitorQuoteBaselinesForRule(items []*competitorquotebaseline.CompetitorQuoteBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DerivePromoPlanRulesFromBaseline(items []*competitorquotebaseline.CompetitorQuoteBaseline) []*PromoPlanRule {
	out := []*PromoPlanRule{}
	for _, item := range items {
		derived := NewPromoPlanRule(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolvePromoPlanRule(item *PromoPlanRule) string {
	return competitorquotebaseline.NormalizeCompetitorQuoteBaselineCode(item.Code)
}
