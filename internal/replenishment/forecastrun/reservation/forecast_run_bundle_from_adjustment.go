package reservation

import (
	demandadjustment "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/adjustment"
	orderproposalbatch "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/batch"
)

func SummarizeOrderProposalAdjustmentsForBundle(items []*orderproposalbatch.OrderProposalAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveForecastRunBundlesFromAdjustment(items []*orderproposalbatch.OrderProposalAdjustment) []*ForecastRunBundle {
	out := []*ForecastRunBundle{}
	for _, item := range items {
		derived := NewForecastRunBundle(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateForecastRunBundle(item *ForecastRunBundle) string {
	return orderproposalbatch.OrderProposalAdjustmentBucket(item.NetTotal())
}

func SummarizeDemandAdjustmentsForBundle(items []*demandadjustment.DemandAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveForecastRunBundlesFromAdjustmentExtra(items []*demandadjustment.DemandAdjustment) []*ForecastRunBundle {
	out := []*ForecastRunBundle{}
	for _, item := range items {
		derived := NewForecastRunBundle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeForecastRunBundle(item *ForecastRunBundle) float64 {
	return demandadjustment.DemandAdjustmentWeight(1, true)
}
