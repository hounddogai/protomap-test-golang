package rollup

import (
	sellertieragreement "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/agreement"
)

func SummarizeSellerTierAgreementsForRollup(items []*sellertieragreement.SellerTierAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveAdaptiveListingQualityRollupsFromAgreement(items []*sellertieragreement.SellerTierAgreement) []*AdaptiveListingQualityRollup {
	out := []*AdaptiveListingQualityRollup{}
	for _, item := range items {
		derived := NewAdaptiveListingQualityRollup(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectAdaptiveListingQualityRollup(item *AdaptiveListingQualityRollup) string {
	return sellertieragreement.SellerTierMetricBucket(item.AdjustedVolume())
}
