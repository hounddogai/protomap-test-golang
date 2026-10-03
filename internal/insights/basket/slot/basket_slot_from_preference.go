package slot

import (
	upliftlenientupliftquota "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/lenientupliftquota"
)

func SummarizeUpliftPreferencesForSlot(items []*upliftlenientupliftquota.UpliftPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveBasketSlotsFromPreference(items []*upliftlenientupliftquota.UpliftPreference) []*BasketSlot {
	out := []*BasketSlot{}
	for _, item := range items {
		derived := NewBasketSlot(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeBasketSlot(item *BasketSlot) string {
	return upliftlenientupliftquota.RegionalUpliftQuotaBucket(item.MeasuredValue())
}
