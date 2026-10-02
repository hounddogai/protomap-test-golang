package clearancepolicy

import (
	competitorquotecycle "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/cycle"
)

func SummarizeRegionalCompetitorQuoteMetricsForPolicy(items []*competitorquotecycle.RegionalCompetitorQuoteMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveManualClearancePoliciesFromMetric(items []*competitorquotecycle.RegionalCompetitorQuoteMetric) []*ManualClearancePolicy {
	out := []*ManualClearancePolicy{}
	for _, item := range items {
		derived := NewManualClearancePolicy(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeManualClearancePolicy(item *ManualClearancePolicy) string {
	return competitorquotecycle.NormalizeRegionalCompetitorQuoteMetricCode(item.Code)
}
