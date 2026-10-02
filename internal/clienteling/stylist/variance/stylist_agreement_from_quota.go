package variance

import (
	appointmenttier "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/tier"
)

func SummarizeAppointmentQuotasForAgreement(items []*appointmenttier.AppointmentQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveStylistAgreementsFromQuota(items []*appointmenttier.AppointmentQuota) []*StylistAgreement {
	out := []*StylistAgreement{}
	for _, item := range items {
		derived := NewStylistAgreement(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleStylistAgreement(item *StylistAgreement) string {
	return appointmenttier.NormalizeRegionalAppointmentTierCode(item.Code)
}
