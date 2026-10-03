package assignment

import (
	endlessaisleclaim "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/claim"
)

func SummarizeEndlessAisleDraftsForBundle(items []*endlessaisleclaim.EndlessAisleDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveEndlessAisleBundlesFromDraft(items []*endlessaisleclaim.EndlessAisleDraft) []*EndlessAisleBundle {
	out := []*EndlessAisleBundle{}
	for _, item := range items {
		derived := NewEndlessAisleBundle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreEndlessAisleBundle(item *EndlessAisleBundle) string {
	return endlessaisleclaim.EndlessAisleDraftBucket(item.MeasuredValue())
}
