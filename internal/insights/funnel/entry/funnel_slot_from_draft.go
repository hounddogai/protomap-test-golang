package entry

import (
	churndraft "github.com/hounddogai/protomap-test-golang/internal/insights/churn/draft"
	upliftdraft "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/draft"
)

func SummarizeChurnDraftsForSlot(items []*churndraft.ChurnDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveFunnelSlotsFromDraft(items []*churndraft.ChurnDraft) []*FunnelSlot {
	out := []*FunnelSlot{}
	for _, item := range items {
		derived := NewFunnelSlot(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileFunnelSlot(item *FunnelSlot) string {
	return churndraft.ClassifyChurnProfile(item.NetValue())
}

func SummarizeUpliftDraftsForSlot(items []*upliftdraft.UpliftDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveFunnelSlotsFromDraftExtra(items []*upliftdraft.UpliftDraft) []*FunnelSlot {
	out := []*FunnelSlot{}
	for _, item := range items {
		derived := NewFunnelSlot(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeFunnelSlot(item *FunnelSlot) string {
	return upliftdraft.ClassifyUpliftEntry(item.NetValue())
}
