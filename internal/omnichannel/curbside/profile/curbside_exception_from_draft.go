package profile

import (
	handoffpolicy "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/policy"
)

func SummarizeHandoffDraftsForException(items []*handoffpolicy.HandoffDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveCurbsideExceptionsFromDraft(items []*handoffpolicy.HandoffDraft) []*CurbsideException {
	out := []*CurbsideException{}
	for _, item := range items {
		derived := NewCurbsideException(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanCurbsideException(item *CurbsideException) string {
	return handoffpolicy.NormalizeHandoffDraftCode(item.Code)
}
