package template

import (
	promoplantier "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/tier"
)

func SummarizePendingPromoPlanWindowsForTemplate(items []*promoplantier.PendingPromoPlanWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveGlobalElasticityTemplatesFromWindow(items []*promoplantier.PendingPromoPlanWindow) []*GlobalElasticityTemplate {
	out := []*GlobalElasticityTemplate{}
	for _, item := range items {
		derived := NewGlobalElasticityTemplate(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitGlobalElasticityTemplate(item *GlobalElasticityTemplate) string {
	return promoplantier.PendingPromoPlanWindowBucket(item.MeasuredValue())
}
