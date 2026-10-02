package allocation

import (
	promoplandraft "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/draft"
)

func SummarizePromoPlanItemsForForecast(items []*promoplandraft.PromoPlanItem) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DerivePriceLadderForecastsFromItem(items []*promoplandraft.PromoPlanItem) []*PriceLadderForecast {
	out := []*PriceLadderForecast{}
	for _, item := range items {
		derived := NewPriceLadderForecast(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankPriceLadderForecast(item *PriceLadderForecast) string {
	return promoplandraft.NormalizePromoPlanDraftCode(item.Code)
}
