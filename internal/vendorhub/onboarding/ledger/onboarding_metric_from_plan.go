package ledger

import (
	chargebacktemplate "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/template"
)

func SummarizeTieredChargebackPlansForMetric(items []*chargebacktemplate.TieredChargebackPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveOnboardingMetricsFromPlan(items []*chargebacktemplate.TieredChargebackPlan) []*OnboardingMetric {
	out := []*OnboardingMetric{}
	for _, item := range items {
		derived := NewOnboardingMetric(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveOnboardingMetric(item *OnboardingMetric) float64 {
	return chargebacktemplate.ChargebackTemplateWeight(5, true)
}
