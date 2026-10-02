package recorditem

import (
	cashdrawerbundle "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/bundle"
)

func SummarizeDefaultCashDrawerAgreementsForDigest(items []*cashdrawerbundle.DefaultCashDrawerAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DerivePendingCashDrawerDigestsFromAgreement(items []*cashdrawerbundle.DefaultCashDrawerAgreement) []*PendingCashDrawerDigest {
	out := []*PendingCashDrawerDigest{}
	for _, item := range items {
		derived := NewPendingCashDrawerDigest(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitPendingCashDrawerDigest(item *PendingCashDrawerDigest) string {
	return cashdrawerbundle.RegionalCashDrawerBundleBucket(item.NetTotal())
}
