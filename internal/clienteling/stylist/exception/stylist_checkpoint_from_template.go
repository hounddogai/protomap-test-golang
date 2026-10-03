package exception

import (
	lookbooksegment "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/segment"
)

func SummarizeLookbookTemplatesForCheckpoint(items []*lookbooksegment.LookbookTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveStylistCheckpointsFromTemplate(items []*lookbooksegment.LookbookTemplate) []*StylistCheckpoint {
	out := []*StylistCheckpoint{}
	for _, item := range items {
		derived := NewStylistCheckpoint(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateStylistCheckpoint(item *StylistCheckpoint) string {
	return lookbooksegment.ClassifyAdaptiveLookbookTemplate(item.ProjectedLoad())
}
