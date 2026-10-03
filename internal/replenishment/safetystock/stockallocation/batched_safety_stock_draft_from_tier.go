package stockallocation

import (
	demandmapping "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/mapping"
)

func SummarizeLegacyDemandTiersForDraft(items []*demandmapping.LegacyDemandTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveBatchedSafetyStockDraftsFromTier(items []*demandmapping.LegacyDemandTier) []*BatchedSafetyStockDraft {
	out := []*BatchedSafetyStockDraft{}
	for _, item := range items {
		derived := NewBatchedSafetyStockDraft(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeBatchedSafetyStockDraft(item *BatchedSafetyStockDraft) string {
	return demandmapping.ClassifyDemandMapping(item.EffectiveTotal())
}
