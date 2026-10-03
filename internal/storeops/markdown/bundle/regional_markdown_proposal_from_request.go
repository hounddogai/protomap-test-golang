package bundle

import (
	handoverhandoverschedule "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/handoverschedule"
)

func SummarizeCappedHandoverRequestsForProposal(items []*handoverhandoverschedule.CappedHandoverRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveRegionalMarkdownProposalsFromRequest(items []*handoverhandoverschedule.CappedHandoverRequest) []*RegionalMarkdownProposal {
	out := []*RegionalMarkdownProposal{}
	for _, item := range items {
		derived := NewRegionalMarkdownProposal(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanRegionalMarkdownProposal(item *RegionalMarkdownProposal) float64 {
	return handoverhandoverschedule.HandoverSummaryWeight(7, true)
}
