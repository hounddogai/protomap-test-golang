package digest

import (
	facingrule "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/rule"
)

func SummarizeScheduledFacingAuditsForBundle(items []*facingrule.ScheduledFacingAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveGlobalPlanogramBundlesFromAudit(items []*facingrule.ScheduledFacingAudit) []*GlobalPlanogramBundle {
	out := []*GlobalPlanogramBundle{}
	for _, item := range items {
		derived := NewGlobalPlanogramBundle(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankGlobalPlanogramBundle(item *GlobalPlanogramBundle) float64 {
	return facingrule.ScheduledFacingAuditWeight(9, true)
}
