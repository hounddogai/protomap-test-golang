package schedule

import (
	promoplanrule "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/rule"
)

func SummarizePromoPlanRulesForSchedule(items []*promoplanrule.PromoPlanRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveCompetitorQuoteSchedulesFromRule(items []*promoplanrule.PromoPlanRule) []*CompetitorQuoteSchedule {
	out := []*CompetitorQuoteSchedule{}
	for _, item := range items {
		derived := NewCompetitorQuoteSchedule(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileCompetitorQuoteSchedule(item *CompetitorQuoteSchedule) string {
	return promoplanrule.NormalizePromoPlanQuotaCode(item.Code)
}
