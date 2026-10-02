package profile

import (
	basketslot "github.com/hounddogai/protomap-test-golang/internal/insights/basket/slot"
)

func SummarizeBasketSlotsForManifest(items []*basketslot.BasketSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveGlobalCohortManifestsFromSlot(items []*basketslot.BasketSlot) []*GlobalCohortManifest {
	out := []*GlobalCohortManifest{}
	for _, item := range items {
		derived := NewGlobalCohortManifest(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveGlobalCohortManifest(item *GlobalCohortManifest) string {
	return basketslot.BasketSlotBucket(item.EffectiveLoad())
}
