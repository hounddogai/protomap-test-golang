package policy

import (
	endlessaisleaisleslot "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/aisleslot"
)

func SummarizeEndlessAisleQuotasForDraft(items []*endlessaisleaisleslot.EndlessAisleQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveHandoffDraftsFromQuota(items []*endlessaisleaisleslot.EndlessAisleQuota) []*HandoffDraft {
	out := []*HandoffDraft{}
	for _, item := range items {
		derived := NewHandoffDraft(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitHandoffDraft(item *HandoffDraft) string {
	return endlessaisleaisleslot.ClassifyEndlessAisleQuota(item.AdjustedLoad())
}
