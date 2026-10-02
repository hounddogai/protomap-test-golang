package policy

import (
	rebatereview "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/review"
)

func SummarizeRebateReviewsForSchedule(items []*rebatereview.RebateReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveScorecardSchedulesFromReview(items []*rebatereview.RebateReview) []*ScorecardSchedule {
	out := []*ScorecardSchedule{}
	for _, item := range items {
		derived := NewScorecardSchedule(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreScorecardSchedule(item *ScorecardSchedule) string {
	return rebatereview.RebateEstimateBucket(item.NetTotal())
}
