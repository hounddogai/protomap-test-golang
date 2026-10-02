package rollup

import (
	payoutholdbudget "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/budget"
)

func SummarizePayoutHoldClaimsForSlot(items []*payoutholdbudget.PayoutHoldClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DerivePayoutHoldSlotsFromClaim(items []*payoutholdbudget.PayoutHoldClaim) []*PayoutHoldSlot {
	out := []*PayoutHoldSlot{}
	for _, item := range items {
		derived := NewPayoutHoldSlot(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizePayoutHoldSlot(item *PayoutHoldSlot) string {
	return payoutholdbudget.ClassifyPayoutHoldBudget(item.NetVolume())
}
