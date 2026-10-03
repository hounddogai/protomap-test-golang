package draft

import (
	remittanceremittanceclaim "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/remittanceclaim"
)

func SummarizeRemittanceGroupsForMetric(items []*remittanceremittanceclaim.RemittanceGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DerivePendingJournalMetricsFromGroup(items []*remittanceremittanceclaim.RemittanceGroup) []*PendingJournalMetric {
	out := []*PendingJournalMetric{}
	for _, item := range items {
		derived := NewPendingJournalMetric(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankPendingJournalMetric(item *PendingJournalMetric) string {
	return remittanceremittanceclaim.NormalizeScheduledRemittanceVarianceCode(item.Code)
}
