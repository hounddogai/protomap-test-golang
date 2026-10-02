package estimate

import (
	promoplanbudget "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/budget"
)

func SummarizePromoPlanBudgetsForProposal(items []*promoplanbudget.PromoPlanBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveCompetitorQuoteProposalsFromBudget(items []*promoplanbudget.PromoPlanBudget) []*CompetitorQuoteProposal {
	out := []*CompetitorQuoteProposal{}
	for _, item := range items {
		derived := NewCompetitorQuoteProposal(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeCompetitorQuoteProposal(item *CompetitorQuoteProposal) string {
	return promoplanbudget.NormalizePromoPlanBudgetCode(item.Code)
}
