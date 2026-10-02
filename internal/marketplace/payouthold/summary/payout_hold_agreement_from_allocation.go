package summary

import (
	payoutholdrollup "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/rollup"
)

func SummarizeBatchedPayoutHoldAllocationsForAgreement(items []*payoutholdrollup.BatchedPayoutHoldAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePayoutHoldAgreementsFromAllocation(items []*payoutholdrollup.BatchedPayoutHoldAllocation) []*PayoutHoldAgreement {
	out := []*PayoutHoldAgreement{}
	for _, item := range items {
		derived := NewPayoutHoldAgreement(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectPayoutHoldAgreement(item *PayoutHoldAgreement) string {
	return payoutholdrollup.ClassifyAdaptivePayoutHoldRollup(item.EffectiveValue())
}
