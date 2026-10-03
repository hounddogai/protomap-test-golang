package churndraft

import (
	churndraft "github.com/hounddogai/protomap-test-golang/internal/insights/churn/draft"
)

func SummarizeChurnDraftsForDraft(items []*churndraft.ChurnDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveWeightedChurnDraftsFromDraft(items []*churndraft.ChurnDraft) []*WeightedChurnDraft {
	out := []*WeightedChurnDraft{}
	for _, item := range items {
		derived := NewWeightedChurnDraft(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveWeightedChurnDraft(item *WeightedChurnDraft) string {
	return churndraft.ClassifyChurnDraft(item.ProjectedTotal())
}
