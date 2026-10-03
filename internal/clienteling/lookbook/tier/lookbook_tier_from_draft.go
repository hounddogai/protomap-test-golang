package tier

import (
	lookbookdraft "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/draft"
)

func SummarizeSeasonalLookbookDraftsForTier(items []*lookbookdraft.SeasonalLookbookDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveLookbookTiersFromDraft(items []*lookbookdraft.SeasonalLookbookDraft) []*LookbookTier {
	out := []*LookbookTier{}
	for _, item := range items {
		derived := NewLookbookTier(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleLookbookTier(item *LookbookTier) string {
	return lookbookdraft.ClassifyRollingLookbookAgreement(item.NetValue())
}
