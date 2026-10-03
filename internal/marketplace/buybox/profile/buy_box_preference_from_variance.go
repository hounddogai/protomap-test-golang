package profile

import (
	commissionrequest "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/request"
)

func SummarizeDefaultCommissionVariancesForPreference(items []*commissionrequest.DefaultCommissionVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveBuyBoxPreferencesFromVariance(items []*commissionrequest.DefaultCommissionVariance) []*BuyBoxPreference {
	out := []*BuyBoxPreference{}
	for _, item := range items {
		derived := NewBuyBoxPreference(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileBuyBoxPreference(item *BuyBoxPreference) string {
	return commissionrequest.NormalizeCommissionRequestCode(item.Code)
}
