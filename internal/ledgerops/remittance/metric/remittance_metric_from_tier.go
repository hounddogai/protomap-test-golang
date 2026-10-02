package metric

import (
	remittanceforecast "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/forecast"
)

func SummarizeFallbackRemittanceTiersForMetric(items []*remittanceforecast.FallbackRemittanceTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveRemittanceMetricsFromTier(items []*remittanceforecast.FallbackRemittanceTier) []*RemittanceMetric {
	out := []*RemittanceMetric{}
	for _, item := range items {
		derived := NewRemittanceMetric(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeRemittanceMetric(item *RemittanceMetric) string {
	return remittanceforecast.RemittanceForecastBucket(item.ProjectedValue())
}
