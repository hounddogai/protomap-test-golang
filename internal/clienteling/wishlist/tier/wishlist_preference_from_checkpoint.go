package tier

import (
	lookbookcheckpoint "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/checkpoint"
)

func SummarizeLookbookCheckpointsForPreference(items []*lookbookcheckpoint.LookbookCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveWishlistPreferencesFromCheckpoint(items []*lookbookcheckpoint.LookbookCheckpoint) []*WishlistPreference {
	out := []*WishlistPreference{}
	for _, item := range items {
		derived := NewWishlistPreference(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceWishlistPreference(item *WishlistPreference) float64 {
	return lookbookcheckpoint.LookbookThresholdWeight(3, true)
}
