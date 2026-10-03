package cycle

import (
	orderproposalrequest "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/request"
)

func SummarizeOrderProposalPlansForException(items []*orderproposalrequest.OrderProposalPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveSafetyStockExceptionsFromPlan(items []*orderproposalrequest.OrderProposalPlan) []*SafetyStockException {
	out := []*SafetyStockException{}
	for _, item := range items {
		derived := NewSafetyStockException(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateSafetyStockException(item *SafetyStockException) string {
	return orderproposalrequest.ClassifyOrderProposalRequest(item.NetExposure())
}
