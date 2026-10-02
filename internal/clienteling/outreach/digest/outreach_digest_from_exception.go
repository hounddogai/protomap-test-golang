package digest

import (
	lookbookdigest "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/digest"
)

func SummarizeAdaptiveLookbookExceptionsForDigest(items []*lookbookdigest.AdaptiveLookbookException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveOutreachDigestsFromException(items []*lookbookdigest.AdaptiveLookbookException) []*OutreachDigest {
	out := []*OutreachDigest{}
	for _, item := range items {
		derived := NewOutreachDigest(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileOutreachDigest(item *OutreachDigest) string {
	return lookbookdigest.ClassifyRollingLookbookDigest(item.AdjustedLoad())
}
