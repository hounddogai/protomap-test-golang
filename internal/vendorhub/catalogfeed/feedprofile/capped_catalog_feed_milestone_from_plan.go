package feedprofile

import (
	chargebacktemplate "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/template"
)

func SummarizeTieredChargebackPlansForMilestone(items []*chargebacktemplate.TieredChargebackPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveCappedCatalogFeedMilestonesFromPlan(items []*chargebacktemplate.TieredChargebackPlan) []*CappedCatalogFeedMilestone {
	out := []*CappedCatalogFeedMilestone{}
	for _, item := range items {
		derived := NewCappedCatalogFeedMilestone(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanCappedCatalogFeedMilestone(item *CappedCatalogFeedMilestone) string {
	return chargebacktemplate.NormalizeScheduledChargebackAuditCode(item.Code)
}
