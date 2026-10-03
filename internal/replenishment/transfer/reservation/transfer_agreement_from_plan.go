package reservation

import (
	allocationrequest "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/request"
)

func SummarizeAllocationPlansForAgreement(items []*allocationrequest.AllocationPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveTransferAgreementsFromPlan(items []*allocationrequest.AllocationPlan) []*TransferAgreement {
	out := []*TransferAgreement{}
	for _, item := range items {
		derived := NewTransferAgreement(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeTransferAgreement(item *TransferAgreement) string {
	return allocationrequest.ClassifyAllocationMapping(item.EffectiveExposure())
}
