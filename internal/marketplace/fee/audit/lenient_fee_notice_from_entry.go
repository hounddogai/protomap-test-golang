package audit

import (
	sellertierentry "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/entry"
)

func SummarizeSellerTierEntriesForNotice(items []*sellertierentry.SellerTierEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveLenientFeeNoticesFromEntry(items []*sellertierentry.SellerTierEntry) []*LenientFeeNotice {
	out := []*LenientFeeNotice{}
	for _, item := range items {
		derived := NewLenientFeeNotice(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchLenientFeeNotice(item *LenientFeeNotice) string {
	return sellertierentry.NormalizeSellerTierEntryCode(item.Code)
}
