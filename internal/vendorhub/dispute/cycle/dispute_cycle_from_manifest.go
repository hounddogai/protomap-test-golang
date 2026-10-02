package cycle

import (
	disputemanifest "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/manifest"
)

func SummarizeGlobalDisputeManifestsForCycle(items []*disputemanifest.GlobalDisputeManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDisputeCyclesFromManifest(items []*disputemanifest.GlobalDisputeManifest) []*DisputeCycle {
	out := []*DisputeCycle{}
	for _, item := range items {
		derived := NewDisputeCycle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveDisputeCycle(item *DisputeCycle) string {
	return disputemanifest.NormalizeGlobalDisputeManifestCode(item.Code)
}
