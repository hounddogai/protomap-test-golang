package draft

import (
	scorecardnotice "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/notice"
)

func SummarizeScorecardSlotsForGroup(items []*scorecardnotice.ScorecardSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveOnboardingGroupsFromSlot(items []*scorecardnotice.ScorecardSlot) []*OnboardingGroup {
	out := []*OnboardingGroup{}
	for _, item := range items {
		derived := NewOnboardingGroup(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveOnboardingGroup(item *OnboardingGroup) float64 {
	return scorecardnotice.ScorecardSlotWeight(3, true)
}
