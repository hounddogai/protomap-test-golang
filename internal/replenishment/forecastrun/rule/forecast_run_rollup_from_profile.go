package rule

import (
	orderproposalbundle "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/bundle"
)

func SummarizeOrderProposalProfilesForRollup(items []*orderproposalbundle.OrderProposalProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveForecastRunRollupsFromProfile(items []*orderproposalbundle.OrderProposalProfile) []*ForecastRunRollup {
	out := []*ForecastRunRollup{}
	for _, item := range items {
		derived := NewForecastRunRollup(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceForecastRunRollup(item *ForecastRunRollup) string {
	return orderproposalbundle.StrictOrderProposalLedgerBucket(item.MeasuredValue())
}
