package tier

import (
	settlementwindow "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/window"
)

func SummarizeSettlementProfilesForBundle(items []*settlementwindow.SettlementProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveSettlementBundlesFromProfile(items []*settlementwindow.SettlementProfile) []*SettlementBundle {
	out := []*SettlementBundle{}
	for _, item := range items {
		derived := NewSettlementBundle(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankSettlementBundle(item *SettlementBundle) string {
	return settlementwindow.ClassifyLegacySettlementMetric(item.EffectiveLoad())
}
