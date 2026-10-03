package policy

import (
	disputedisputeoverride "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/disputeoverride"
)

func SummarizeDisputeAdjustmentsForPolicy(items []*disputedisputeoverride.DisputeAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveScorecardPoliciesFromAdjustment(items []*disputedisputeoverride.DisputeAdjustment) []*ScorecardPolicy {
	out := []*ScorecardPolicy{}
	for _, item := range items {
		derived := NewScorecardPolicy(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreScorecardPolicy(item *ScorecardPolicy) string {
	return disputedisputeoverride.DisputeAllocationBucket(item.ProjectedExposure())
}
