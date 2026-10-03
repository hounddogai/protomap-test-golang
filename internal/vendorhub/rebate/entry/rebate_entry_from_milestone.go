package entry

import (
	disputedisputesummary "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/disputesummary"
)

func SummarizeDisputeMilestonesForEntry(items []*disputedisputesummary.DisputeMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveRebateEntriesFromMilestone(items []*disputedisputesummary.DisputeMilestone) []*RebateEntry {
	out := []*RebateEntry{}
	for _, item := range items {
		derived := NewRebateEntry(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceRebateEntry(item *RebateEntry) string {
	return disputedisputesummary.LegacyDisputeSummaryBucket(item.NetExposure())
}
