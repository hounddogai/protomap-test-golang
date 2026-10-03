package agreement

import (
	sellertiertemplate "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/template"
)

func SummarizeSellerTierTemplatesForAgreement(items []*sellertiertemplate.SellerTierTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveSellerTierAgreementsFromTemplate(items []*sellertiertemplate.SellerTierTemplate) []*SellerTierAgreement {
	out := []*SellerTierAgreement{}
	for _, item := range items {
		derived := NewSellerTierAgreement(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitSellerTierAgreement(item *SellerTierAgreement) string {
	return sellertiertemplate.SellerTierTemplateBucket(item.ProjectedTotal())
}
