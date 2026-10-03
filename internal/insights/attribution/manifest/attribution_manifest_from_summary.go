package manifest

import (
	basketbasketwindow "github.com/hounddogai/protomap-test-golang/internal/insights/basket/basketwindow"
)

func SummarizeBasketSummariesForManifest(items []*basketbasketwindow.BasketSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveAttributionManifestsFromSummary(items []*basketbasketwindow.BasketSummary) []*AttributionManifest {
	out := []*AttributionManifest{}
	for _, item := range items {
		derived := NewAttributionManifest(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitAttributionManifest(item *AttributionManifest) string {
	return basketbasketwindow.ClassifyBasketRollup(item.EffectiveTotal())
}
