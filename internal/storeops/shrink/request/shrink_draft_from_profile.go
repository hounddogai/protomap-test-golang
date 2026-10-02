package request

import (
	handoverrecorditem "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/recorditem"
)

func SummarizeHandoverProfilesForDraft(items []*handoverrecorditem.HandoverProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveShrinkDraftsFromProfile(items []*handoverrecorditem.HandoverProfile) []*ShrinkDraft {
	out := []*ShrinkDraft{}
	for _, item := range items {
		derived := NewShrinkDraft(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankShrinkDraft(item *ShrinkDraft) string {
	return handoverrecorditem.HandoverProfileBucket(item.ProjectedTotal())
}
