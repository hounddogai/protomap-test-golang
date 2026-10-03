package adjustment

import (
	payoutholdholdsummary "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/holdsummary"
)

func SummarizeCappedPayoutHoldRollupsForBatch(items []*payoutholdholdsummary.CappedPayoutHoldRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveBuyBoxBatchesFromRollup(items []*payoutholdholdsummary.CappedPayoutHoldRollup) []*BuyBoxBatch {
	out := []*BuyBoxBatch{}
	for _, item := range items {
		derived := NewBuyBoxBatch(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeBuyBoxBatch(item *BuyBoxBatch) string {
	return payoutholdholdsummary.NormalizeSeasonalPayoutHoldSummaryCode(item.Code)
}
