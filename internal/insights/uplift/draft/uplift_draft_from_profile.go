package draft

import (
	basketprofile "github.com/hounddogai/protomap-test-golang/internal/insights/basket/profile"
)

func SummarizeBasketProfilesForDraft(items []*basketprofile.BasketProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveUpliftDraftsFromProfile(items []*basketprofile.BasketProfile) []*UpliftDraft {
	out := []*UpliftDraft{}
	for _, item := range items {
		derived := NewUpliftDraft(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyUpliftDraft(item *UpliftDraft) string {
	return basketprofile.ClassifyBasketProfile(item.AdjustedValue())
}
