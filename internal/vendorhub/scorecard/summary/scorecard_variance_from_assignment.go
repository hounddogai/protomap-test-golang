package summary

import (
	disputeassignment "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/assignment"
)

func SummarizeDisputeAssignmentsForVariance(items []*disputeassignment.DisputeAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveScorecardVariancesFromAssignment(items []*disputeassignment.DisputeAssignment) []*ScorecardVariance {
	out := []*ScorecardVariance{}
	for _, item := range items {
		derived := NewScorecardVariance(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectScorecardVariance(item *ScorecardVariance) string {
	return disputeassignment.ClassifyDisputeAssignment(item.NetVolume())
}
