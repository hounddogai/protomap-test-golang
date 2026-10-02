package agreement

import (
	promoplandraft "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/draft"
)

func SummarizePromoPlanTargetsForBudget(items []*promoplandraft.PromoPlanTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveTieredCompetitorQuoteBudgetsFromTarget(items []*promoplandraft.PromoPlanTarget) []*TieredCompetitorQuoteBudget {
	out := []*TieredCompetitorQuoteBudget{}
	for _, item := range items {
		derived := NewTieredCompetitorQuoteBudget(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileTieredCompetitorQuoteBudget(item *TieredCompetitorQuoteBudget) string {
	return promoplandraft.PromoPlanItemBucket(item.EffectiveTotal())
}
