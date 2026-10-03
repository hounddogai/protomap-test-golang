package ledger

import (
	churnquota "github.com/hounddogai/protomap-test-golang/internal/insights/churn/quota"
)

func SummarizeChurnCyclesForRollup(items []*churnquota.ChurnCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveChurnRollupsFromCycle(items []*churnquota.ChurnCycle) []*ChurnRollup {
	out := []*ChurnRollup{}
	for _, item := range items {
		derived := NewChurnRollup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeChurnRollup(item *ChurnRollup) string {
	return churnquota.ClassifyChurnGroup(item.WeightedValue())
}
