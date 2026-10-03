// Command clientelingctl runs clienteling's jobs against sample data.
package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	appointmentforecast "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/forecast"
	outreachquota "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/quota"
	stylistwindow "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/window"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func main() {
	clockValue := clock.System()
	commands := map[string]func() bool{
		"appointment-forecast": func() bool {
			store := appointmentforecast.NewMemoryAppointmentForecastStore()
			for index := range 3 {
				store.Save(appointmentforecast.NewAppointmentForecast(fmt.Sprintf("appointment-forecast-%v", index), fmt.Sprintf("Sample appointment forecast %v", index)))
			}
			flow := appointmentforecast.NewAppointmentForecastCoordinator(store, clockValue)
			if err := flow.Open("appointment-forecast-0"); err != nil {
				return false
			}
			items := store.List()
			report := appointmentforecast.BuildAppointmentForecastReport("Appointment Forecast", items, clockValue)
			fmt.Println(report.Render())
			return flow.Scan(int(time.Now().Unix())) >= 0
		},
		"outreach-threshold": func() bool {
			store := outreachquota.NewMemoryOutreachThresholdStore()
			for index := range 3 {
				store.Save(outreachquota.NewOutreachThreshold(fmt.Sprintf("outreach-threshold-%v", index), fmt.Sprintf("Sample outreach threshold %v", index)))
			}
			flow := outreachquota.NewOutreachThresholdDesk(store, clockValue, flags.NewRegistry())
			if err := flow.Open("outreach-threshold-0"); err != nil {
				return false
			}
			items := store.List()
			report := outreachquota.BuildOutreachThresholdReport("Outreach Threshold", items, clockValue)
			fmt.Println(report.Render())
			return flow.Audit(int(time.Now().Unix())) >= 0
		},
		"stylist-target": func() bool {
			store := stylistwindow.NewMemoryStylistTargetStore()
			for index := range 9 {
				store.Save(stylistwindow.NewStylistTarget(fmt.Sprintf("stylist-target-%v", index), fmt.Sprintf("Sample stylist target %v", index)))
			}
			flow := stylistwindow.NewStylistTargetWorkflow(store, clockValue, flags.NewRegistry())
			if err := flow.Advance("stylist-target-0"); err != nil {
				return false
			}
			items := store.List()
			report := stylistwindow.BuildStylistTargetReport("Stylist Target", items, clockValue)
			fmt.Println(report.Render())
			return flow.Sweep(int(time.Now().Unix())) >= 0
		},
	}
	failed := 0
	for _, name := range slices.Sorted(maps.Keys(commands)) {
		command := commands[name]
		if !command() {
			fmt.Println(fmt.Sprintf("%v failed", name))
			failed += 1
		}
	}
	if failed > 0 {
		os.Exit(1)
	}
}
