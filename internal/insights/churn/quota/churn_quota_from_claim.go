package quota

import (
	funnelledger "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/ledger"
)

func SummarizeFunnelClaimsForQuota(items []*funnelledger.FunnelClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveChurnQuotasFromClaim(items []*funnelledger.FunnelClaim) []*ChurnQuota {
	out := []*ChurnQuota{}
	for _, item := range items {
		derived := NewChurnQuota(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyChurnQuota(item *ChurnQuota) string {
	return funnelledger.ClassifyFunnelClaim(item.AdjustedExposure())
}
