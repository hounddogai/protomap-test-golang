package draft

import (
	basketprofile "github.com/hounddogai/protomap-test-golang/internal/insights/basket/profile"
)

func SummarizeBasketEstimatesForProfile(items []*basketprofile.BasketEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveChurnProfilesFromEstimate(items []*basketprofile.BasketEstimate) []*ChurnProfile {
	out := []*ChurnProfile{}
	for _, item := range items {
		derived := NewChurnProfile(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchChurnProfile(item *ChurnProfile) string {
	return basketprofile.BasketEstimateBucket(item.MeasuredValue())
}
