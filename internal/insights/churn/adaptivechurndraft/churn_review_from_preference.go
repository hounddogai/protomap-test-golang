package adaptivechurndraft

import (
	attributionschedule "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/schedule"
)

func SummarizeScheduledAttributionPreferencesForReview(items []*attributionschedule.ScheduledAttributionPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveChurnReviewsFromPreference(items []*attributionschedule.ScheduledAttributionPreference) []*ChurnReview {
	out := []*ChurnReview{}
	for _, item := range items {
		derived := NewChurnReview(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeChurnReview(item *ChurnReview) string {
	return attributionschedule.AttributionAuditBucket(item.NetExposure())
}
