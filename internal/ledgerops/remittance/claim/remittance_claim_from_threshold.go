package claim

import (
	accrualforecast "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/forecast"
)

func SummarizeSeasonalAccrualThresholdsForClaim(items []*accrualforecast.SeasonalAccrualThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveRemittanceClaimsFromThreshold(items []*accrualforecast.SeasonalAccrualThreshold) []*RemittanceClaim {
	out := []*RemittanceClaim{}
	for _, item := range items {
		derived := NewRemittanceClaim(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchRemittanceClaim(item *RemittanceClaim) string {
	return accrualforecast.AccrualTemplateBucket(item.MeasuredValue())
}
