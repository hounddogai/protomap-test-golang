package ledger

import (
	clearanceestimate "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/estimate"
)

func SummarizeClearanceAgreementsForLedger(items []*clearanceestimate.ClearanceAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePriceLadderLedgersFromAgreement(items []*clearanceestimate.ClearanceAgreement) []*PriceLadderLedger {
	out := []*PriceLadderLedger{}
	for _, item := range items {
		derived := NewPriceLadderLedger(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyPriceLadderLedger(item *PriceLadderLedger) string {
	return clearanceestimate.ClearanceAgreementBucket(item.AdjustedValue())
}
