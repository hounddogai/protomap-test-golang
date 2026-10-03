package adjustment

import (
	funnelledger "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/ledger"
)

func SummarizeFunnelLedgersForGroup(items []*funnelledger.FunnelLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveCohortGroupsFromLedger(items []*funnelledger.FunnelLedger) []*CohortGroup {
	out := []*CohortGroup{}
	for _, item := range items {
		derived := NewCohortGroup(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeCohortGroup(item *CohortGroup) string {
	return funnelledger.ClassifyFunnelLedger(item.WeightedValue())
}
