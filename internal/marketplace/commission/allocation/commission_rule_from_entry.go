package allocation

import (
	listingqualityestimate "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/estimate"
)

func SummarizeDefaultListingQualityEntriesForRule(items []*listingqualityestimate.DefaultListingQualityEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveCommissionRulesFromEntry(items []*listingqualityestimate.DefaultListingQualityEntry) []*CommissionRule {
	out := []*CommissionRule{}
	for _, item := range items {
		derived := NewCommissionRule(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeCommissionRule(item *CommissionRule) string {
	return listingqualityestimate.NormalizeListingQualityLedgerCode(item.Code)
}
