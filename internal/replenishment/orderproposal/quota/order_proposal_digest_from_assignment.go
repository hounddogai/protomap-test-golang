package quota

import (
	safetystocksegment "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/segment"
)

func SummarizeSeasonalSafetyStockAssignmentsForDigest(items []*safetystocksegment.SeasonalSafetyStockAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveOrderProposalDigestsFromAssignment(items []*safetystocksegment.SeasonalSafetyStockAssignment) []*OrderProposalDigest {
	out := []*OrderProposalDigest{}
	for _, item := range items {
		derived := NewOrderProposalDigest(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectOrderProposalDigest(item *OrderProposalDigest) string {
	return safetystocksegment.ClassifySafetyStockScore(item.AdjustedExposure())
}
