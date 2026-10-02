package manifest

import (
	rangereviewgroup "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/group"
)

func SummarizeRangeReviewProposalsForManifest(items []*rangereviewgroup.RangeReviewProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveRangeReviewManifestsFromProposal(items []*rangereviewgroup.RangeReviewProposal) []*RangeReviewManifest {
	out := []*RangeReviewManifest{}
	for _, item := range items {
		derived := NewRangeReviewManifest(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyRangeReviewManifest(item *RangeReviewManifest) string {
	return rangereviewgroup.RangeReviewProposalBucket(item.NetTotal())
}
