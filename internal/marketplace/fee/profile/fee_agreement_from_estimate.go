package profile

import (
	buyboxtemplate "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/template"
)

func SummarizeBuyBoxEstimatesForAgreement(items []*buyboxtemplate.BuyBoxEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveFeeAgreementsFromEstimate(items []*buyboxtemplate.BuyBoxEstimate) []*FeeAgreement {
	out := []*FeeAgreement{}
	for _, item := range items {
		derived := NewFeeAgreement(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitFeeAgreement(item *FeeAgreement) string {
	return buyboxtemplate.NormalizeBuyBoxEstimateCode(item.Code)
}
