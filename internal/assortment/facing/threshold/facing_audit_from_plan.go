package threshold

import (
	localizationquota "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/quota"
)

func SummarizeTieredLocalizationPlansForAudit(items []*localizationquota.TieredLocalizationPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveFacingAuditsFromPlan(items []*localizationquota.TieredLocalizationPlan) []*FacingAudit {
	out := []*FacingAudit{}
	for _, item := range items {
		derived := NewFacingAudit(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectFacingAudit(item *FacingAudit) string {
	return localizationquota.NormalizeTieredLocalizationPlanCode(item.Code)
}
