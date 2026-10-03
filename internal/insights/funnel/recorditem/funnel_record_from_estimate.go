package recorditem

import (
	cohortcheckpoint "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/checkpoint"
)

func SummarizeCohortEstimatesForRecord(items []*cohortcheckpoint.CohortEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveFunnelRecordsFromEstimate(items []*cohortcheckpoint.CohortEstimate) []*FunnelRecord {
	out := []*FunnelRecord{}
	for _, item := range items {
		derived := NewFunnelRecord(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputeFunnelRecord(item *FunnelRecord) string {
	return cohortcheckpoint.CohortCheckpointBucket(item.NetVolume())
}
