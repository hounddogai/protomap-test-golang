package threshold

import (
	taskagreement "github.com/hounddogai/protomap-test-golang/internal/storeops/task/agreement"
)

func SummarizeAdaptiveTaskProposalsForThreshold(items []*taskagreement.AdaptiveTaskProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveShrinkThresholdsFromProposal(items []*taskagreement.AdaptiveTaskProposal) []*ShrinkThreshold {
	out := []*ShrinkThreshold{}
	for _, item := range items {
		derived := NewShrinkThreshold(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitShrinkThreshold(item *ShrinkThreshold) string {
	return taskagreement.AdaptiveTaskProposalBucket(item.WeightedLoad())
}
