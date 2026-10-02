package exception

import (
	preferencecheckpoint "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/checkpoint"
)

func SummarizePreferenceBundlesForException(items []*preferencecheckpoint.PreferenceBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveWeightedWishlistExceptionsFromBundle(items []*preferencecheckpoint.PreferenceBundle) []*WeightedWishlistException {
	out := []*WeightedWishlistException{}
	for _, item := range items {
		derived := NewWeightedWishlistException(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeWeightedWishlistException(item *WeightedWishlistException) string {
	return preferencecheckpoint.ClassifyPreferenceCheckpoint(item.MeasuredValue())
}
