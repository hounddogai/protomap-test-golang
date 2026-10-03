package template

import (
	chargebackschedule "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/schedule"
)

func SummarizeChargebackSchedulesForCycle(items []*chargebackschedule.ChargebackSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveCatalogFeedCyclesFromSchedule(items []*chargebackschedule.ChargebackSchedule) []*CatalogFeedCycle {
	out := []*CatalogFeedCycle{}
	for _, item := range items {
		derived := NewCatalogFeedCycle(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeCatalogFeedCycle(item *CatalogFeedCycle) float64 {
	return chargebackschedule.PendingChargebackTemplateWeight(9, true)
}
