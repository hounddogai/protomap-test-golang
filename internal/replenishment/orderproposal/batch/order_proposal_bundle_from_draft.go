package batch

import (
	demandadjustment "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/adjustment"
)

func SummarizeDemandDraftsForBundle(items []*demandadjustment.DemandDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveOrderProposalBundlesFromDraft(items []*demandadjustment.DemandDraft) []*OrderProposalBundle {
	out := []*OrderProposalBundle{}
	for _, item := range items {
		derived := NewOrderProposalBundle(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyOrderProposalBundle(item *OrderProposalBundle) string {
	return demandadjustment.ClassifyDemandLedger(item.EffectiveLoad())
}
