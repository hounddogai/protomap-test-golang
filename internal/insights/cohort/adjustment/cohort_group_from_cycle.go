package adjustment

import (
	churnquota "github.com/hounddogai/protomap-test-golang/internal/insights/churn/quota"
)

func SummarizeChurnCyclesForGroup(items []*churnquota.ChurnCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveCohortGroupsFromCycle(items []*churnquota.ChurnCycle) []*CohortGroup {
	out := []*CohortGroup{}
	for _, item := range items {
		derived := NewCohortGroup(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectCohortGroup(item *CohortGroup) string {
	return churnquota.ChurnCycleBucket(item.WeightedValue())
}
