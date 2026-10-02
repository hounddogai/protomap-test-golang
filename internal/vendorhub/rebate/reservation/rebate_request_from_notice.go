package reservation

import (
	scorecardnotice "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/notice"
)

func SummarizeScorecardNoticesForRequest(items []*scorecardnotice.ScorecardNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveRebateRequestsFromNotice(items []*scorecardnotice.ScorecardNotice) []*RebateRequest {
	out := []*RebateRequest{}
	for _, item := range items {
		derived := NewRebateRequest(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeRebateRequest(item *RebateRequest) string {
	return scorecardnotice.NormalizeScorecardRuleCode(item.Code)
}
