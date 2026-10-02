package agreement

import (
	taskadaptivetaskwindow "github.com/hounddogai/protomap-test-golang/internal/storeops/task/adaptivetaskwindow"
)

func SummarizeTieredTaskBundlesForAgreement(items []*taskadaptivetaskwindow.TieredTaskBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveAdaptiveTaskAgreementsFromBundle(items []*taskadaptivetaskwindow.TieredTaskBundle) []*AdaptiveTaskAgreement {
	out := []*AdaptiveTaskAgreement{}
	for _, item := range items {
		derived := NewAdaptiveTaskAgreement(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankAdaptiveTaskAgreement(item *AdaptiveTaskAgreement) float64 {
	return taskadaptivetaskwindow.TieredTaskBundleWeight(2, true)
}
