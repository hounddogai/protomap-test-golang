package proposal

import (
	demandmapping "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/mapping"
)

func SummarizeDemandMappingsForCycle(items []*demandmapping.DemandMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveBatchedDemandCyclesFromMapping(items []*demandmapping.DemandMapping) []*BatchedDemandCycle {
	out := []*BatchedDemandCycle{}
	for _, item := range items {
		derived := NewBatchedDemandCycle(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeBatchedDemandCycle(item *BatchedDemandCycle) string {
	return demandmapping.ClassifyDemandMapping(item.WeightedExposure())
}
