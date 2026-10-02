package draft

import (
	rebateproposal "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/proposal"
)

func SummarizeRebateDigestsForGroup(items []*rebateproposal.RebateDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveRegionalChargebackGroupsFromDigest(items []*rebateproposal.RebateDigest) []*RegionalChargebackGroup {
	out := []*RegionalChargebackGroup{}
	for _, item := range items {
		derived := NewRegionalChargebackGroup(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectRegionalChargebackGroup(item *RegionalChargebackGroup) string {
	return rebateproposal.ClassifyRebateDigest(item.ProjectedValue())
}
