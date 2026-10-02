package allocation

import (
	localizationquota "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/quota"
)

func SummarizeTieredLocalizationPlansForProposal(items []*localizationquota.TieredLocalizationPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveListingProposalsFromPlan(items []*localizationquota.TieredLocalizationPlan) []*ListingProposal {
	out := []*ListingProposal{}
	for _, item := range items {
		derived := NewListingProposal(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitListingProposal(item *ListingProposal) string {
	return localizationquota.NormalizeTieredLocalizationPlanCode(item.Code)
}
