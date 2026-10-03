package target

import (
	facingagreement "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/agreement"
)

func SummarizeFacingAgreementsForTarget(items []*facingagreement.FacingAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveDelistingTargetsFromAgreement(items []*facingagreement.FacingAgreement) []*DelistingTarget {
	out := []*DelistingTarget{}
	for _, item := range items {
		derived := NewDelistingTarget(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanDelistingTarget(item *DelistingTarget) string {
	return facingagreement.NormalizeFacingClaimCode(item.Code)
}
