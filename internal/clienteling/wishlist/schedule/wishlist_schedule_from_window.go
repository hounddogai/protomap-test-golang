package schedule

import (
	preferenceagreement "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/agreement"
)

func SummarizePreferenceWindowsForSchedule(items []*preferenceagreement.PreferenceWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveWishlistSchedulesFromWindow(items []*preferenceagreement.PreferenceWindow) []*WishlistSchedule {
	out := []*WishlistSchedule{}
	for _, item := range items {
		derived := NewWishlistSchedule(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeWishlistSchedule(item *WishlistSchedule) string {
	return preferenceagreement.NormalizeWeightedPreferenceBaselineCode(item.Code)
}
