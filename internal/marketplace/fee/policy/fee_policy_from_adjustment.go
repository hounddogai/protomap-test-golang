package policy

import (
	feegroup "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/group"
)

func SummarizeFeeAdjustmentsForPolicy(items []*feegroup.FeeAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveFeePoliciesFromAdjustment(items []*feegroup.FeeAdjustment) []*FeePolicy {
	out := []*FeePolicy{}
	for _, item := range items {
		derived := NewFeePolicy(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateFeePolicy(item *FeePolicy) string {
	return feegroup.ClassifyFeeMapping(item.NetValue())
}
