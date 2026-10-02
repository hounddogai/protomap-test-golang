package mapping

import (
	funnelentry "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/entry"
)

func SummarizeFunnelSlotsForMapping(items []*funnelentry.FunnelSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveCohortMappingsFromSlot(items []*funnelentry.FunnelSlot) []*CohortMapping {
	out := []*CohortMapping{}
	for _, item := range items {
		derived := NewCohortMapping(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceCohortMapping(item *CohortMapping) float64 {
	return funnelentry.FunnelEntryWeight(3, true)
}
