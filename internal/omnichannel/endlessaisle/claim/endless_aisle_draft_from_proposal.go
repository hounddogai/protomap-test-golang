package claim

import (
	endlessaisleaisleslot "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/aisleslot"
)

func SummarizeEndlessAisleProposalsForDraft(items []*endlessaisleaisleslot.EndlessAisleProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveEndlessAisleDraftsFromProposal(items []*endlessaisleaisleslot.EndlessAisleProposal) []*EndlessAisleDraft {
	out := []*EndlessAisleDraft{}
	for _, item := range items {
		derived := NewEndlessAisleDraft(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleEndlessAisleDraft(item *EndlessAisleDraft) string {
	return endlessaisleaisleslot.ClassifyEndlessAisleWindow(item.AdjustedValue())
}
