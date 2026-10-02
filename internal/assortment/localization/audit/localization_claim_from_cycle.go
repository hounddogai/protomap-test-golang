package audit

import (
	facingagreement "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/agreement"
)

func SummarizeFacingCyclesForClaim(items []*facingagreement.FacingCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveLocalizationClaimsFromCycle(items []*facingagreement.FacingCycle) []*LocalizationClaim {
	out := []*LocalizationClaim{}
	for _, item := range items {
		derived := NewLocalizationClaim(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyLocalizationClaim(item *LocalizationClaim) string {
	return facingagreement.NormalizeFacingAgreementCode(item.Code)
}
