package aisleslot

import (
	handoffcheckpoint "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/checkpoint"
)

func SummarizeHandoffTiersForQuota(items []*handoffcheckpoint.HandoffTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveEndlessAisleQuotasFromTier(items []*handoffcheckpoint.HandoffTier) []*EndlessAisleQuota {
	out := []*EndlessAisleQuota{}
	for _, item := range items {
		derived := NewEndlessAisleQuota(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveEndlessAisleQuota(item *EndlessAisleQuota) float64 {
	return handoffcheckpoint.HandoffCheckpointWeight(2, true)
}
