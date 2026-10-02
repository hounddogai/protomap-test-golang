package budget

import (
	preferenceplan "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/plan"
)

func SummarizePreferenceGroupsForCheckpoint(items []*preferenceplan.PreferenceGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveWishlistCheckpointsFromGroup(items []*preferenceplan.PreferenceGroup) []*WishlistCheckpoint {
	out := []*WishlistCheckpoint{}
	for _, item := range items {
		derived := NewWishlistCheckpoint(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreWishlistCheckpoint(item *WishlistCheckpoint) string {
	return preferenceplan.PreferenceGroupBucket(item.NetValue())
}
