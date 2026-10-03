package threshold

import (
	disputedisputeoverride "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/disputeoverride"
)

func SummarizePrimaryDisputeOverridesForProfile(items []*disputedisputeoverride.PrimaryDisputeOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveDisputeProfilesFromOverride(items []*disputedisputeoverride.PrimaryDisputeOverride) []*DisputeProfile {
	out := []*DisputeProfile{}
	for _, item := range items {
		derived := NewDisputeProfile(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectDisputeProfile(item *DisputeProfile) string {
	return disputedisputeoverride.DisputeAllocationBucket(item.MeasuredValue())
}
