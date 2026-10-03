// Command omnichannelctl runs omnichannel's jobs against sample data.
package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	curbsidebudget "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/budget"
	endlessaisleschedule "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/schedule"
	shipfromstoreallocation "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/allocation"
)

func main() {
	clockValue := clock.System()
	commands := map[string]func() bool{
		"curbside-budget": func() bool {
			store := curbsidebudget.NewMemoryCurbsideBudgetStore()
			for index := range 6 {
				store.Save(curbsidebudget.NewCurbsideBudget(fmt.Sprintf("curbside-budget-%v", index), fmt.Sprintf("Sample curbside budget %v", index)))
			}
			flow := curbsidebudget.NewCurbsideBudgetManager(store, clockValue)
			if err := flow.Submit("curbside-budget-0"); err != nil {
				return false
			}
			items := store.List()
			report := curbsidebudget.BuildCurbsideBudgetReport("Curbside Budget", items, clockValue)
			fmt.Println(report.Render())
			return flow.Sweep(int(time.Now().Unix())) >= 0
		},
		"ship-from-store-allocation": func() bool {
			store := shipfromstoreallocation.NewMemoryShipFromStoreAllocationStore()
			for index := range 5 {
				store.Save(shipfromstoreallocation.NewShipFromStoreAllocation(fmt.Sprintf("ship-from-store-allocation-%v", index), fmt.Sprintf("Sample ship from store allocation %v", index)))
			}
			flow := shipfromstoreallocation.NewShipFromStoreAllocationManager(store, clockValue, flags.NewRegistry())
			if err := flow.Start("ship-from-store-allocation-0"); err != nil {
				return false
			}
			items := store.List()
			report := shipfromstoreallocation.BuildShipFromStoreAllocationReport("Ship From Store Allocation", items, clockValue)
			fmt.Println(report.Render())
			return flow.ReviewStale(int(time.Now().Unix())) >= 0
		},
		"endless-aisle-plan": func() bool {
			store := endlessaisleschedule.NewMemoryEndlessAislePlanStore()
			for index := range 7 {
				store.Save(endlessaisleschedule.NewEndlessAislePlan(fmt.Sprintf("endless-aisle-plan-%v", index), fmt.Sprintf("Sample endless aisle plan %v", index)))
			}
			flow := endlessaisleschedule.NewEndlessAislePlanManager(store, clockValue)
			if err := flow.Start("endless-aisle-plan-0"); err != nil {
				return false
			}
			items := store.List()
			report := endlessaisleschedule.BuildEndlessAislePlanReport("Endless Aisle Plan", items, clockValue)
			fmt.Println(report.Render())
			return flow.ReviewStale(int(time.Now().Unix())) >= 0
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
