package recorditem

import (
	priceladderproposal "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/proposal"
)

func SummarizeStrictPriceLadderAuditsForRecord(items []*priceladderproposal.StrictPriceLadderAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePriceZoneRecordsFromAudit(items []*priceladderproposal.StrictPriceLadderAudit) []*PriceZoneRecord {
	out := []*PriceZoneRecord{}
	for _, item := range items {
		derived := NewPriceZoneRecord(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyPriceZoneRecord(item *PriceZoneRecord) float64 {
	return priceladderproposal.PrimaryPriceLadderProposalWeight(1, true)
}
