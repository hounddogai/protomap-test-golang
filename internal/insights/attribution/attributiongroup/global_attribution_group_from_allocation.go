package attributiongroup

import (
	basketbasketdigest "github.com/hounddogai/protomap-test-golang/internal/insights/basket/basketdigest"
)

func SummarizeLegacyBasketAllocationsForGroup(items []*basketbasketdigest.LegacyBasketAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveGlobalAttributionGroupsFromAllocation(items []*basketbasketdigest.LegacyBasketAllocation) []*GlobalAttributionGroup {
	out := []*GlobalAttributionGroup{}
	for _, item := range items {
		derived := NewGlobalAttributionGroup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeGlobalAttributionGroup(item *GlobalAttributionGroup) string {
	return basketbasketdigest.NormalizeBasketAgreementCode(item.Code)
}
