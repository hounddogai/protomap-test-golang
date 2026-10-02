package exception

import (
	chargebackrule "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/rule"
)

func SummarizeCappedChargebackPreferencesForException(items []*chargebackrule.CappedChargebackPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveAdaptiveCatalogFeedExceptionsFromPreference(items []*chargebackrule.CappedChargebackPreference) []*AdaptiveCatalogFeedException {
	out := []*AdaptiveCatalogFeedException{}
	for _, item := range items {
		derived := NewAdaptiveCatalogFeedException(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyAdaptiveCatalogFeedExceptionExtra(item *AdaptiveCatalogFeedException) string {
	return chargebackrule.ClassifyRollingChargebackMilestone(item.EffectiveValue())
}
