package forecast

import (
	lookbookweightedlookbookcheckpoint "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/weightedlookbookcheckpoint"
)

func SummarizeLenientLookbookCheckpointsForDraft(items []*lookbookweightedlookbookcheckpoint.LenientLookbookCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveGlobalWishlistDraftsFromCheckpoint(items []*lookbookweightedlookbookcheckpoint.LenientLookbookCheckpoint) []*GlobalWishlistDraft {
	out := []*GlobalWishlistDraft{}
	for _, item := range items {
		derived := NewGlobalWishlistDraft(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanGlobalWishlistDraft(item *GlobalWishlistDraft) string {
	return lookbookweightedlookbookcheckpoint.NormalizeLenientLookbookCheckpointCode(item.Code)
}
