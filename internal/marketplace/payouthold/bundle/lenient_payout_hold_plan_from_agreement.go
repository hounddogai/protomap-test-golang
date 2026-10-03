package bundle

import (
	payoutholdsummary "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/summary"
)

func SummarizePayoutHoldAgreementsForPlan(items []*payoutholdsummary.PayoutHoldAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveLenientPayoutHoldPlansFromAgreement(items []*payoutholdsummary.PayoutHoldAgreement) []*LenientPayoutHoldPlan {
	out := []*LenientPayoutHoldPlan{}
	for _, item := range items {
		derived := NewLenientPayoutHoldPlan(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateLenientPayoutHoldPlan(item *LenientPayoutHoldPlan) string {
	return payoutholdsummary.ClassifyLenientPayoutHoldSummary(item.NetExposure())
}
