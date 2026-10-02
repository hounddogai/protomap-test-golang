package digest

import (
	promoplandraft "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/draft"
)

func SummarizePromoPlanTargetsForBaseline(items []*promoplandraft.PromoPlanTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveAdaptivePromoPlanBaselinesFromTarget(items []*promoplandraft.PromoPlanTarget) []*AdaptivePromoPlanBaseline {
	out := []*AdaptivePromoPlanBaseline{}
	for _, item := range items {
		derived := NewAdaptivePromoPlanBaseline(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateAdaptivePromoPlanBaseline(item *AdaptivePromoPlanBaseline) string {
	return promoplandraft.NormalizePromoPlanDraftCode(item.Code)
}
