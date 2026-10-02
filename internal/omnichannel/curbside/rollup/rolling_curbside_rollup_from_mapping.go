package rollup

import (
	endlessaislegroup "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/group"
)

func SummarizePrimaryEndlessAisleMappingsForRollup(items []*endlessaislegroup.PrimaryEndlessAisleMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveRollingCurbsideRollupsFromMapping(items []*endlessaislegroup.PrimaryEndlessAisleMapping) []*RollingCurbsideRollup {
	out := []*RollingCurbsideRollup{}
	for _, item := range items {
		derived := NewRollingCurbsideRollup(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeRollingCurbsideRollup(item *RollingCurbsideRollup) string {
	return endlessaislegroup.NormalizeEndlessAisleLedgerCode(item.Code)
}
