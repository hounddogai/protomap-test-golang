package estimate

import (
	upliftupliftquota "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/upliftquota"
)

func SummarizeUpliftBaselinesForBudget(items []*upliftupliftquota.UpliftBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveBasketBudgetsFromBaseline(items []*upliftupliftquota.UpliftBaseline) []*BasketBudget {
	out := []*BasketBudget{}
	for _, item := range items {
		derived := NewBasketBudget(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyBasketBudget(item *BasketBudget) string {
	return upliftupliftquota.NormalizeUpliftBaselineCode(item.Code)
}
