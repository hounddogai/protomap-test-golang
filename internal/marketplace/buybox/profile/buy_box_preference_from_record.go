package profile

import (
	payoutholdtarget "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/target"
)

func SummarizePayoutHoldRecordsForPreference(items []*payoutholdtarget.PayoutHoldRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveBuyBoxPreferencesFromRecord(items []*payoutholdtarget.PayoutHoldRecord) []*BuyBoxPreference {
	out := []*BuyBoxPreference{}
	for _, item := range items {
		derived := NewBuyBoxPreference(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeBuyBoxPreference(item *BuyBoxPreference) string {
	return payoutholdtarget.PayoutHoldRecordBucket(item.AdjustedLoad())
}
