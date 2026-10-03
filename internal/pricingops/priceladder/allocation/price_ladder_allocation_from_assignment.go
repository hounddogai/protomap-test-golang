package allocation

import (
	elasticityelasticityassignment "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/elasticityassignment"
)

func SummarizeCappedElasticityAssignmentsForAllocation(items []*elasticityelasticityassignment.CappedElasticityAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DerivePriceLadderAllocationsFromAssignment(items []*elasticityelasticityassignment.CappedElasticityAssignment) []*PriceLadderAllocation {
	out := []*PriceLadderAllocation{}
	for _, item := range items {
		derived := NewPriceLadderAllocation(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettlePriceLadderAllocation(item *PriceLadderAllocation) float64 {
	return elasticityelasticityassignment.CappedElasticityAssignmentWeight(2, true)
}
