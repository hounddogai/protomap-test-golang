package cycle

import (
	safetystockquota "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/quota"
)

func SummarizeSafetyStockQuotasForRecord(items []*safetystockquota.SafetyStockQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveOrderProposalRecordsFromQuota(items []*safetystockquota.SafetyStockQuota) []*OrderProposalRecord {
	out := []*OrderProposalRecord{}
	for _, item := range items {
		derived := NewOrderProposalRecord(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleOrderProposalRecord(item *OrderProposalRecord) float64 {
	return safetystockquota.ScheduledSafetyStockAssignmentWeight(6, true)
}
