package rule

import (
	clearanceassignment "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/assignment"
)

func SummarizeClearanceAssignmentsForQuota(items []*clearanceassignment.ClearanceAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DerivePromoPlanQuotasFromAssignment(items []*clearanceassignment.ClearanceAssignment) []*PromoPlanQuota {
	out := []*PromoPlanQuota{}
	for _, item := range items {
		derived := NewPromoPlanQuota(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyPromoPlanQuotaExtra(item *PromoPlanQuota) string {
	return clearanceassignment.ClassifyClearanceSnapshot(item.NetValue())
}
