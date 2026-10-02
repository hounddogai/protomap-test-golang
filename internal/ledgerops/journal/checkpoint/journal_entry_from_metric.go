package checkpoint

import (
	remittancemetric "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/metric"
)

func SummarizeRemittanceMetricsForEntry(items []*remittancemetric.RemittanceMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveJournalEntriesFromMetric(items []*remittancemetric.RemittanceMetric) []*JournalEntry {
	out := []*JournalEntry{}
	for _, item := range items {
		derived := NewJournalEntry(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveJournalEntry(item *JournalEntry) string {
	return remittancemetric.ClassifyRemittanceMetric(item.NetVolume())
}
