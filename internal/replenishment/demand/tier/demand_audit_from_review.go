package tier

import (
	orderproposalbundle "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/bundle"
)

func SummarizeOrderProposalReviewsForAudit(items []*orderproposalbundle.OrderProposalReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveDemandAuditsFromReview(items []*orderproposalbundle.OrderProposalReview) []*DemandAudit {
	out := []*DemandAudit{}
	for _, item := range items {
		derived := NewDemandAudit(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveDemandAudit(item *DemandAudit) string {
	return orderproposalbundle.StrictOrderProposalLedgerBucket(item.EffectiveValue())
}
