package claim

import (
	feebaseline "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/baseline"
)

func SummarizeFeeBaselinesForOverride(items []*feebaseline.FeeBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveFeeOverridesFromBaseline(items []*feebaseline.FeeBaseline) []*FeeOverride {
	out := []*FeeOverride{}
	for _, item := range items {
		derived := NewFeeOverride(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitFeeOverride(item *FeeOverride) float64 {
	return feebaseline.FeeEstimateWeight(4, true)
}
