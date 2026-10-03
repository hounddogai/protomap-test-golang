package template

import (
	catalogfeedbundle "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/bundle"
)

func SummarizeLegacyCatalogFeedProfilesForAudit(items []*catalogfeedbundle.LegacyCatalogFeedProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveScheduledChargebackAuditsFromProfile(items []*catalogfeedbundle.LegacyCatalogFeedProfile) []*ScheduledChargebackAudit {
	out := []*ScheduledChargebackAudit{}
	for _, item := range items {
		derived := NewScheduledChargebackAudit(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyScheduledChargebackAudit(item *ScheduledChargebackAudit) string {
	return catalogfeedbundle.ClassifyRegionalCatalogFeedMilestone(item.MeasuredValue())
}
