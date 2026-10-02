package manifest

import (
	scorecardproposal "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/proposal"
)

func SummarizeScorecardAdjustmentsForBundle(items []*scorecardproposal.ScorecardAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveDisputeBundlesFromAdjustment(items []*scorecardproposal.ScorecardAdjustment) []*DisputeBundle {
	out := []*DisputeBundle{}
	for _, item := range items {
		derived := NewDisputeBundle(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileDisputeBundle(item *DisputeBundle) string {
	return scorecardproposal.ScorecardGroupBucket(item.WeightedTotal())
}
