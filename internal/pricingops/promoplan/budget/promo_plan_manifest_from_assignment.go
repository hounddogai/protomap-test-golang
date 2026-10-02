package budget

import (
	clearancedigest "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/digest"
)

func SummarizeFallbackClearanceAssignmentsForManifest(items []*clearancedigest.FallbackClearanceAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DerivePromoPlanManifestsFromAssignment(items []*clearancedigest.FallbackClearanceAssignment) []*PromoPlanManifest {
	out := []*PromoPlanManifest{}
	for _, item := range items {
		derived := NewPromoPlanManifest(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyPromoPlanManifest(item *PromoPlanManifest) float64 {
	return clearancedigest.FallbackClearanceAssignmentWeight(2, true)
}
