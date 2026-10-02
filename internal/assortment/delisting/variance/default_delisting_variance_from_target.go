package variance

import (
	facingschedule "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/schedule"
)

func SummarizeFacingTargetsForVariance(items []*facingschedule.FacingTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveDefaultDelistingVariancesFromTarget(items []*facingschedule.FacingTarget) []*DefaultDelistingVariance {
	out := []*DefaultDelistingVariance{}
	for _, item := range items {
		derived := NewDefaultDelistingVariance(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeDefaultDelistingVariance(item *DefaultDelistingVariance) float64 {
	return facingschedule.FacingTargetWeight(7, true)
}
