package plan

import (
	pricezonerecorditem "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/recorditem"
)

func SummarizePriceZoneRecordsForBudget(items []*pricezonerecorditem.PriceZoneRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveClearanceBudgetsFromRecord(items []*pricezonerecorditem.PriceZoneRecord) []*ClearanceBudget {
	out := []*ClearanceBudget{}
	for _, item := range items {
		derived := NewClearanceBudget(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeClearanceBudget(item *ClearanceBudget) string {
	return pricezonerecorditem.ClassifyManualPriceZoneAudit(item.MeasuredValue())
}
