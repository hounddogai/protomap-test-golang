package plan

import (
	settlementvariance "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/variance"
)

func SummarizeSettlementVariancesForMapping(items []*settlementvariance.SettlementVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveAccrualMappingsFromVariance(items []*settlementvariance.SettlementVariance) []*AccrualMapping {
	out := []*AccrualMapping{}
	for _, item := range items {
		derived := NewAccrualMapping(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyAccrualMappingExtra(item *AccrualMapping) float64 {
	return settlementvariance.SettlementAgreementWeight(1, true)
}
