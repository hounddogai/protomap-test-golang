// Command insightsctl runs insights's jobs against sample data.
package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	attributionrule "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/rule"
	funnelrecorditem "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/recorditem"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func main() {
	clockValue := clock.System()
	commands := map[string]func() bool{
		"funnel-record": func() bool {
			store := funnelrecorditem.NewMemoryFunnelRecordStore()
			for index := range 10 {
				store.Save(funnelrecorditem.NewFunnelRecord(fmt.Sprintf("funnel-record-%v", index), fmt.Sprintf("Sample funnel record %v", index)))
			}
			flow := funnelrecorditem.NewFunnelRecordDesk(store, clockValue)
			if err := flow.Start("funnel-record-0"); err != nil {
				return false
			}
			items := store.List()
			report := funnelrecorditem.BuildFunnelRecordReport("Funnel Record", items, clockValue)
			fmt.Println(report.Render())
			return flow.Sweep(int(time.Now().Unix())) >= 0
		},
		"attribution-target": func() bool {
			store := attributionrule.NewMemoryAttributionTargetStore()
			for index := range 3 {
				store.Save(attributionrule.NewAttributionTarget(fmt.Sprintf("attribution-target-%v", index), fmt.Sprintf("Sample attribution target %v", index)))
			}
			flow := attributionrule.NewAttributionTargetWorkflow(store, clockValue)
			if err := flow.Submit("attribution-target-0"); err != nil {
				return false
			}
			items := store.List()
			report := attributionrule.BuildAttributionTargetReport("Attribution Target", items, clockValue)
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
