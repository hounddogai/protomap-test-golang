package mapping

import (
	demandgroup "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/group"
)

func SummarizeGlobalDemandDigestsForMapping(items []*demandgroup.GlobalDemandDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDemandMappingsFromDigest(items []*demandgroup.GlobalDemandDigest) []*DemandMapping {
	out := []*DemandMapping{}
	for _, item := range items {
		derived := NewDemandMapping(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceDemandMapping(item *DemandMapping) float64 {
	return demandgroup.DemandGroupWeight(8, true)
}
