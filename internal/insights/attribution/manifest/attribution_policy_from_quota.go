package manifest

import (
	attributionsnapshot "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/snapshot"
)

func SummarizeAttributionQuotasForPolicy(items []*attributionsnapshot.AttributionQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveAttributionPoliciesFromQuota(items []*attributionsnapshot.AttributionQuota) []*AttributionPolicy {
	out := []*AttributionPolicy{}
	for _, item := range items {
		derived := NewAttributionPolicy(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileAttributionPolicy(item *AttributionPolicy) string {
	return attributionsnapshot.NormalizeAttributionQuotaCode(item.Code)
}
