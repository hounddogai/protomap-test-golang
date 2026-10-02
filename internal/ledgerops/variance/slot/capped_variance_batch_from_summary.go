package slot

import (
	settlementreservation "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/reservation"
)

func SummarizeSettlementSummariesForBatch(items []*settlementreservation.SettlementSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveCappedVarianceBatchesFromSummary(items []*settlementreservation.SettlementSummary) []*CappedVarianceBatch {
	out := []*CappedVarianceBatch{}
	for _, item := range items {
		derived := NewCappedVarianceBatch(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateCappedVarianceBatch(item *CappedVarianceBatch) float64 {
	return settlementreservation.SettlementMetricWeight(6, true)
}
