package slot

import (
	chargebackpreference "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/preference"
)

func SummarizeChargebackMetricsForBudget(items []*chargebackpreference.ChargebackMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDefaultChargebackBudgetsFromMetric(items []*chargebackpreference.ChargebackMetric) []*DefaultChargebackBudget {
	out := []*DefaultChargebackBudget{}
	for _, item := range items {
		derived := NewDefaultChargebackBudget(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeDefaultChargebackBudget(item *DefaultChargebackBudget) string {
	return chargebackpreference.ClassifyChargebackPreference(item.NetValue())
}
