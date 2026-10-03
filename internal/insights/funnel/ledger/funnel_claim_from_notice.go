package ledger

import (
	funnelpreference "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/preference"
)

func SummarizeFunnelNoticesForClaim(items []*funnelpreference.FunnelNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveFunnelClaimsFromNotice(items []*funnelpreference.FunnelNotice) []*FunnelClaim {
	out := []*FunnelClaim{}
	for _, item := range items {
		derived := NewFunnelClaim(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveFunnelClaim(item *FunnelClaim) string {
	return funnelpreference.NormalizeFunnelNoticeCode(item.Code)
}
