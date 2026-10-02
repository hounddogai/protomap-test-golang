package upliftquota

import (
	churntemplate "github.com/hounddogai/protomap-test-golang/internal/insights/churn/template"
)

func SummarizeChurnMetricsForQuota(items []*churntemplate.ChurnMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveTieredUpliftQuotasFromMetric(items []*churntemplate.ChurnMetric) []*TieredUpliftQuota {
	out := []*TieredUpliftQuota{}
	for _, item := range items {
		derived := NewTieredUpliftQuota(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeTieredUpliftQuota(item *TieredUpliftQuota) float64 {
	return churntemplate.ChurnTemplateWeight(3, true)
}
