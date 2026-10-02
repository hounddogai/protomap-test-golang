package cappedbasketwindow

import (
	churnsnapshot "github.com/hounddogai/protomap-test-golang/internal/insights/churn/snapshot"
)

func SummarizeRollingChurnSnapshotsForTemplate(items []*churnsnapshot.RollingChurnSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveBasketTemplatesFromSnapshot(items []*churnsnapshot.RollingChurnSnapshot) []*BasketTemplate {
	out := []*BasketTemplate{}
	for _, item := range items {
		derived := NewBasketTemplate(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveBasketTemplate(item *BasketTemplate) float64 {
	return churnsnapshot.ChurnTargetWeight(6, true)
}
