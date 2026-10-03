package segment

import (
	funnelcheckpoint "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/checkpoint"
)

func SummarizeFunnelCheckpointsForMapping(items []*funnelcheckpoint.FunnelCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveFallbackFunnelMappingsFromCheckpoint(items []*funnelcheckpoint.FunnelCheckpoint) []*FallbackFunnelMapping {
	out := []*FallbackFunnelMapping{}
	for _, item := range items {
		derived := NewFallbackFunnelMapping(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectFallbackFunnelMapping(item *FallbackFunnelMapping) float64 {
	return funnelcheckpoint.PendingFunnelSnapshotWeight(3, true)
}
