package localizationplan

import (
	localizationaudit "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/audit"
)

func SummarizeLocalizationClaimsForScore(items []*localizationaudit.LocalizationClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveStrictLocalizationScoresFromClaim(items []*localizationaudit.LocalizationClaim) []*StrictLocalizationScore {
	out := []*StrictLocalizationScore{}
	for _, item := range items {
		derived := NewStrictLocalizationScore(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyStrictLocalizationScore(item *StrictLocalizationScore) float64 {
	return localizationaudit.LocalizationAuditWeight(1, true)
}
