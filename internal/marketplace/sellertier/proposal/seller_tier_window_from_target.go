package proposal

import (
	payoutholdpolicy "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/policy"
)

func SummarizePayoutHoldTargetsForWindow(items []*payoutholdpolicy.PayoutHoldTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveSellerTierWindowsFromTarget(items []*payoutholdpolicy.PayoutHoldTarget) []*SellerTierWindow {
	out := []*SellerTierWindow{}
	for _, item := range items {
		derived := NewSellerTierWindow(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeSellerTierWindow(item *SellerTierWindow) string {
	return payoutholdpolicy.NormalizePayoutHoldTargetCode(item.Code)
}
