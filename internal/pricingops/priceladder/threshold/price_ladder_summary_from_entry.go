package threshold

import (
	elasticityschedule "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/schedule"
)

func SummarizeCappedElasticityEntriesForSummary(items []*elasticityschedule.CappedElasticityEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePriceLadderSummariesFromEntry(items []*elasticityschedule.CappedElasticityEntry) []*PriceLadderSummary {
	out := []*PriceLadderSummary{}
	for _, item := range items {
		derived := NewPriceLadderSummary(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizePriceLadderSummary(item *PriceLadderSummary) string {
	return elasticityschedule.ClassifyCappedElasticityEntry(item.MeasuredValue())
}
