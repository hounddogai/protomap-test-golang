package wishlisttier

import (
	outreachmapping "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/mapping"
)

func SummarizeOutreachRollupsForVariance(items []*outreachmapping.OutreachRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveWishlistVariancesFromRollup(items []*outreachmapping.OutreachRollup) []*WishlistVariance {
	out := []*WishlistVariance{}
	for _, item := range items {
		derived := NewWishlistVariance(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeWishlistVariance(item *WishlistVariance) string {
	return outreachmapping.NormalizeOutreachAuditCode(item.Code)
}
