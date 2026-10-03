package audit

import (
	feevariance "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/variance"
)

func SummarizeFeeVariancesForAudit(items []*feevariance.FeeVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveListingQualityAuditsFromVariance(items []*feevariance.FeeVariance) []*ListingQualityAudit {
	out := []*ListingQualityAudit{}
	for _, item := range items {
		derived := NewListingQualityAudit(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateListingQualityAudit(item *ListingQualityAudit) float64 {
	return feevariance.LegacyFeeQuotaWeight(7, true)
}
