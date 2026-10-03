package baseline

import (
	buyboxprofile "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/profile"
)

func SummarizeLenientBuyBoxProfilesForProfile(items []*buyboxprofile.LenientBuyBoxProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DerivePendingFeeProfilesFromProfile(items []*buyboxprofile.LenientBuyBoxProfile) []*PendingFeeProfile {
	out := []*PendingFeeProfile{}
	for _, item := range items {
		derived := NewPendingFeeProfile(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettlePendingFeeProfile(item *PendingFeeProfile) string {
	return buyboxprofile.NormalizeBuyBoxClaimCode(item.Code)
}
