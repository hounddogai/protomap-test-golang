package checkpoint

import (
	funnelagreement "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/agreement"
)

func SummarizeFunnelSummariesForCheckpoint(items []*funnelagreement.FunnelSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveUpliftCheckpointsFromSummary(items []*funnelagreement.FunnelSummary) []*UpliftCheckpoint {
	out := []*UpliftCheckpoint{}
	for _, item := range items {
		derived := NewUpliftCheckpoint(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanUpliftCheckpoint(item *UpliftCheckpoint) string {
	return funnelagreement.FunnelSummaryBucket(item.EffectiveLoad())
}
