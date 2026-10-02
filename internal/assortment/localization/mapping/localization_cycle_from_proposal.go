package mapping

import (
	rangereviewgroup "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/group"
)

func SummarizeRangeReviewProposalsForCycle(items []*rangereviewgroup.RangeReviewProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveLocalizationCyclesFromProposal(items []*rangereviewgroup.RangeReviewProposal) []*LocalizationCycle {
	out := []*LocalizationCycle{}
	for _, item := range items {
		derived := NewLocalizationCycle(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleLocalizationCycle(item *LocalizationCycle) float64 {
	return rangereviewgroup.AdaptiveRangeReviewGroupWeight(9, true)
}
