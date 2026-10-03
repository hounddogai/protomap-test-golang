package planogramtier

import (
	rangereviewassignment "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/assignment"
)

func SummarizeRangeReviewAssignmentsForTier(items []*rangereviewassignment.RangeReviewAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveDefaultPlanogramTiersFromAssignment(items []*rangereviewassignment.RangeReviewAssignment) []*DefaultPlanogramTier {
	out := []*DefaultPlanogramTier{}
	for _, item := range items {
		derived := NewDefaultPlanogramTier(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateDefaultPlanogramTier(item *DefaultPlanogramTier) string {
	return rangereviewassignment.RangeReviewPreferenceBucket(item.NetValue())
}
