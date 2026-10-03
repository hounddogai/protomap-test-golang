package baseline

import (
	disputemanifest "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/manifest"
)

func SummarizeDisputeRecordsForBaseline(items []*disputemanifest.DisputeRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveRebateBaselinesFromRecord(items []*disputemanifest.DisputeRecord) []*RebateBaseline {
	out := []*RebateBaseline{}
	for _, item := range items {
		derived := NewRebateBaseline(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceRebateBaseline(item *RebateBaseline) string {
	return disputemanifest.NormalizeGlobalDisputeManifestCode(item.Code)
}
