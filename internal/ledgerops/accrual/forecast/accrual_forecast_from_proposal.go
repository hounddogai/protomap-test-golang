package forecast

import (
	accrualbundle "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/bundle"
)

func SummarizeAccrualProposalsForForecast(items []*accrualbundle.AccrualProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveAccrualForecastsFromProposal(items []*accrualbundle.AccrualProposal) []*AccrualForecast {
	out := []*AccrualForecast{}
	for _, item := range items {
		derived := NewAccrualForecast(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchAccrualForecast(item *AccrualForecast) float64 {
	return accrualbundle.AccrualEntryWeight(1, true)
}
