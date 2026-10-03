package baseline

import (
	planogramclaim "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/claim"
)

func SummarizePlanogramAgreementsForBundle(items []*planogramclaim.PlanogramAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveLocalizationBundlesFromAgreement(items []*planogramclaim.PlanogramAgreement) []*LocalizationBundle {
	out := []*LocalizationBundle{}
	for _, item := range items {
		derived := NewLocalizationBundle(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeLocalizationBundle(item *LocalizationBundle) string {
	return planogramclaim.PlanogramClaimBucket(item.ProjectedLoad())
}
