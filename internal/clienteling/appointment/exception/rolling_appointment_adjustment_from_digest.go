package exception

import (
	lookbookprofile "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/profile"
)

func SummarizeLookbookDigestsForAdjustment(items []*lookbookprofile.LookbookDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveRollingAppointmentAdjustmentsFromDigest(items []*lookbookprofile.LookbookDigest) []*RollingAppointmentAdjustment {
	out := []*RollingAppointmentAdjustment{}
	for _, item := range items {
		derived := NewRollingAppointmentAdjustment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyRollingAppointmentAdjustment(item *RollingAppointmentAdjustment) string {
	return lookbookprofile.DefaultLookbookThresholdBucket(item.EffectiveExposure())
}
