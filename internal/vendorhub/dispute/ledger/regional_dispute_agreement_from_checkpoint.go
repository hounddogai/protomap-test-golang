package ledger

import (
	scorecardrecorditem "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/recorditem"
)

func SummarizeScorecardCheckpointsForAgreement(items []*scorecardrecorditem.ScorecardCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveRegionalDisputeAgreementsFromCheckpoint(items []*scorecardrecorditem.ScorecardCheckpoint) []*RegionalDisputeAgreement {
	out := []*RegionalDisputeAgreement{}
	for _, item := range items {
		derived := NewRegionalDisputeAgreement(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeRegionalDisputeAgreement(item *RegionalDisputeAgreement) float64 {
	return scorecardrecorditem.ScorecardSegmentWeight(4, true)
}
