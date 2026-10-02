package chargebackpreference

import (
	disputeplan "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/plan"
)

func SummarizeDisputeClaimsForCycle(items []*disputeplan.DisputeClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveChargebackCyclesFromClaim(items []*disputeplan.DisputeClaim) []*ChargebackCycle {
	out := []*ChargebackCycle{}
	for _, item := range items {
		derived := NewChargebackCycle(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanChargebackCycle(item *ChargebackCycle) string {
	return disputeplan.DisputePlanBucket(item.MeasuredValue())
}
