package metric

import (
	commissionforecast "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/forecast"
)

func SummarizeCommissionBaselinesForSegment(items []*commissionforecast.CommissionBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveSellerTierSegmentsFromBaseline(items []*commissionforecast.CommissionBaseline) []*SellerTierSegment {
	out := []*SellerTierSegment{}
	for _, item := range items {
		derived := NewSellerTierSegment(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleSellerTierSegment(item *SellerTierSegment) string {
	return commissionforecast.ClassifyCommissionBaseline(item.NetLoad())
}
