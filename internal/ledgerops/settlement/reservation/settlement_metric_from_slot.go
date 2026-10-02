package reservation

import (
	remittanceslot "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/slot"
)

func SummarizeRemittanceSlotsForMetric(items []*remittanceslot.RemittanceSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveSettlementMetricsFromSlot(items []*remittanceslot.RemittanceSlot) []*SettlementMetric {
	out := []*SettlementMetric{}
	for _, item := range items {
		derived := NewSettlementMetric(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifySettlementMetric(item *SettlementMetric) string {
	return remittanceslot.ClassifyRemittanceBundle(item.MeasuredValue())
}
