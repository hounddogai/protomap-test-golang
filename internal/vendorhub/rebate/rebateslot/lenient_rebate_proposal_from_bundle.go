package rebateslot

import (
	scorecardestimate "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/estimate"
)

func SummarizeBatchedScorecardBundlesForProposal(items []*scorecardestimate.BatchedScorecardBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveLenientRebateProposalsFromBundle(items []*scorecardestimate.BatchedScorecardBundle) []*LenientRebateProposal {
	out := []*LenientRebateProposal{}
	for _, item := range items {
		derived := NewLenientRebateProposal(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectLenientRebateProposal(item *LenientRebateProposal) float64 {
	return scorecardestimate.ScorecardEstimateWeight(2, true)
}
