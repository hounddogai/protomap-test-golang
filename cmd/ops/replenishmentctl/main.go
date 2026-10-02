// Command replenishmentctl runs replenishment's jobs against sample data.
package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	allocationrequest "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/request"
	forecastrunthreshold "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/threshold"
	safetystockestimate "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/estimate"
)

func main() {
	clockValue := clock.System()
	commands := map[string]func() bool{
		"safety-stock-estimate": func() bool {
			store := safetystockestimate.NewMemorySafetyStockEstimateStore()
			for index := range 3 {
				store.Save(safetystockestimate.NewSafetyStockEstimate(fmt.Sprintf("safety-stock-estimate-%v", index), fmt.Sprintf("Sample safety stock estimate %v", index)))
			}
			flow := safetystockestimate.NewSafetyStockEstimateCoordinator(store, clockValue)
			if err := flow.Submit("safety-stock-estimate-0"); err != nil {
				return false
			}
			items := store.List()
			report := safetystockestimate.BuildSafetyStockEstimateReport("Safety Stock Estimate", items, clockValue)
			fmt.Println(report.Render())
			return flow.Sweep(int(time.Now().Unix())) >= 0
		},
		"forecast-run-threshold": func() bool {
			store := forecastrunthreshold.NewMemoryForecastRunThresholdStore()
			for index := range 3 {
				store.Save(forecastrunthreshold.NewForecastRunThreshold(fmt.Sprintf("forecast-run-threshold-%v", index), fmt.Sprintf("Sample forecast run threshold %v", index)))
			}
			flow := forecastrunthreshold.NewForecastRunThresholdCoordinator(store, clockValue, flags.NewRegistry())
			if err := flow.Advance("forecast-run-threshold-0"); err != nil {
				return false
			}
			items := store.List()
			report := forecastrunthreshold.BuildForecastRunThresholdReport("Forecast Run Threshold", items, clockValue)
			fmt.Println(report.Render())
			return flow.Audit(int(time.Now().Unix())) >= 0
		},
		"allocation-mapping": func() bool {
			store := allocationrequest.NewMemoryAllocationMappingStore()
			for index := range 5 {
				store.Save(allocationrequest.NewAllocationMapping(fmt.Sprintf("allocation-mapping-%v", index), fmt.Sprintf("Sample allocation mapping %v", index)))
			}
			flow := allocationrequest.NewAllocationMappingWorkflow(store, clockValue)
			if err := flow.Submit("allocation-mapping-0"); err != nil {
				return false
			}
			items := store.List()
			report := allocationrequest.BuildAllocationMappingReport("Allocation Mapping", items, clockValue)
			fmt.Println(report.Render())
			return flow.Scan(int(time.Now().Unix())) >= 0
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
