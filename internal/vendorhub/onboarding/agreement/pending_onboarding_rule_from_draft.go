package agreement

import (
	rebateslot "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/slot"
)

func SummarizeSeasonalRebateDraftsForRule(items []*rebateslot.SeasonalRebateDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePendingOnboardingRulesFromDraft(items []*rebateslot.SeasonalRebateDraft) []*PendingOnboardingRule {
	out := []*PendingOnboardingRule{}
	for _, item := range items {
		derived := NewPendingOnboardingRule(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankPendingOnboardingRule(item *PendingOnboardingRule) string {
	return rebateslot.ClassifyRebateSlot(item.NetLoad())
}
