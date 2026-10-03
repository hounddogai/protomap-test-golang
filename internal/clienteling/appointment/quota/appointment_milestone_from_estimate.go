package quota

import (
	preferencetieredpreferenceestimate "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/tieredpreferenceestimate"
)

func SummarizeScheduledPreferenceEstimatesForMilestone(items []*preferencetieredpreferenceestimate.ScheduledPreferenceEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveAppointmentMilestonesFromEstimate(items []*preferencetieredpreferenceestimate.ScheduledPreferenceEstimate) []*AppointmentMilestone {
	out := []*AppointmentMilestone{}
	for _, item := range items {
		derived := NewAppointmentMilestone(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanAppointmentMilestone(item *AppointmentMilestone) string {
	return preferencetieredpreferenceestimate.PreferenceRollupBucket(item.ProjectedTotal())
}
