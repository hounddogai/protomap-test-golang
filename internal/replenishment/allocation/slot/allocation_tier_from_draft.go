package slot

import (
	demandadjustment "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/adjustment"
)

func SummarizeDemandDraftsForTier(items []*demandadjustment.DemandDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveAllocationTiersFromDraft(items []*demandadjustment.DemandDraft) []*AllocationTier {
	out := []*AllocationTier{}
	for _, item := range items {
		derived := NewAllocationTier(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreAllocationTier(item *AllocationTier) string {
	return demandadjustment.ClassifyDemandLedger(item.ProjectedTotal())
}
