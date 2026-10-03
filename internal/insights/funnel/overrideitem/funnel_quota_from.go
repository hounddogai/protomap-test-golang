package overrideitem

import (
	funnelagreement "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/agreement"
)

func SummarizeFunnelPoliciesForQuota(items []*funnelagreement.FunnelPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveFunnelQuotasFromPolicy(items []*funnelagreement.FunnelPolicy) []*FunnelQuota {
	out := []*FunnelQuota{}
	for _, item := range items {
		derived := NewFunnelQuota(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectFunnelQuota(item *FunnelQuota) string {
	return funnelagreement.FunnelSummaryBucket(item.WeightedExposure())
}
