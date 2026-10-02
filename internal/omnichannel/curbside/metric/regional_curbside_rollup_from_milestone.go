package metric

import (
	endlessaislerule "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/rule"
)

func SummarizeEndlessAisleMilestonesForRollup(items []*endlessaislerule.EndlessAisleMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveRegionalCurbsideRollupsFromMilestone(items []*endlessaislerule.EndlessAisleMilestone) []*RegionalCurbsideRollup {
	out := []*RegionalCurbsideRollup{}
	for _, item := range items {
		derived := NewRegionalCurbsideRollup(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleRegionalCurbsideRollup(item *RegionalCurbsideRollup) string {
	return endlessaislerule.EndlessAisleTemplateBucket(item.ProjectedTotal())
}
