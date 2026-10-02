package preference

import (
	allocationaudit "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/audit"
	demandtier "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/tier"
)

func SummarizeAdaptiveAllocationAuditsForReservation(items []*allocationaudit.AdaptiveAllocationAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveDefaultForecastRunReservationsFromAudit(items []*allocationaudit.AdaptiveAllocationAudit) []*DefaultForecastRunReservation {
	out := []*DefaultForecastRunReservation{}
	for _, item := range items {
		derived := NewDefaultForecastRunReservation(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceDefaultForecastRunReservation(item *DefaultForecastRunReservation) string {
	return allocationaudit.ClassifyAdaptiveAllocationAudit(item.WeightedVolume())
}

func SummarizeStrictDemandAuditsForReservation(items []*demandtier.StrictDemandAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveDefaultForecastRunReservationsFromAuditExtra(items []*demandtier.StrictDemandAudit) []*DefaultForecastRunReservation {
	out := []*DefaultForecastRunReservation{}
	for _, item := range items {
		derived := NewDefaultForecastRunReservation(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateDefaultForecastRunReservation(item *DefaultForecastRunReservation) string {
	return demandtier.StrictDemandAuditBucket(item.WeightedVolume())
}
