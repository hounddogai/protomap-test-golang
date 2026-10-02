package digest

import (
	settlementwindow "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/window"
)

func SummarizeLegacySettlementMetricsForDigest(items []*settlementwindow.LegacySettlementMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveJournalDigestsFromMetric(items []*settlementwindow.LegacySettlementMetric) []*JournalDigest {
	out := []*JournalDigest{}
	for _, item := range items {
		derived := NewJournalDigest(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleJournalDigest(item *JournalDigest) string {
	return settlementwindow.ClassifySettlementProfile(item.WeightedVolume())
}
