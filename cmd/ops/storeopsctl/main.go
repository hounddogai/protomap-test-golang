// Command storeopsctl runs storeops's jobs against sample data.
package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	cashdrawerclaim "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/claim"
	handoverledger "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/ledger"
	shiftrule "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/rule"
	taskquota "github.com/hounddogai/protomap-test-golang/internal/storeops/task/quota"
)

func main() {
	clockValue := clock.System()
	commands := map[string]func() bool{
		"shift-rule": func() bool {
			store := shiftrule.NewMemoryShiftRuleStore()
			for index := range 5 {
				store.Save(shiftrule.NewShiftRule(fmt.Sprintf("shift-rule-%v", index), fmt.Sprintf("Sample shift rule %v", index)))
			}
			flow := shiftrule.NewShiftRuleManager(store, clockValue)
			if err := flow.Advance("shift-rule-0"); err != nil {
				return false
			}
			items := store.List()
			report := shiftrule.BuildShiftRuleReport("Shift Rule", items, clockValue)
			fmt.Println(report.Render())
			return flow.Scan(int(time.Now().Unix())) >= 0
		},
		"task-segment": func() bool {
			store := taskquota.NewMemoryTaskSegmentStore()
			for index := range 5 {
				store.Save(taskquota.NewTaskSegment(fmt.Sprintf("task-segment-%v", index), fmt.Sprintf("Sample task segment %v", index)))
			}
			flow := taskquota.NewTaskSegmentCoordinator(store, clockValue)
			if err := flow.Start("task-segment-0"); err != nil {
				return false
			}
			items := store.List()
			report := taskquota.BuildTaskSegmentReport("Task Segment", items, clockValue)
			fmt.Println(report.Render())
			return flow.Audit(int(time.Now().Unix())) >= 0
		},
		"handover-ledger": func() bool {
			store := handoverledger.NewMemoryHandoverLedgerStore()
			for index := range 6 {
				store.Save(handoverledger.NewHandoverLedger(fmt.Sprintf("handover-ledger-%v", index), fmt.Sprintf("Sample handover ledger %v", index)))
			}
			flow := handoverledger.NewHandoverLedgerDesk(store, clockValue, flags.NewRegistry())
			if err := flow.Start("handover-ledger-0"); err != nil {
				return false
			}
			items := store.List()
			report := handoverledger.BuildHandoverLedgerReport("Handover Ledger", items, clockValue)
			fmt.Println(report.Render())
			return flow.ReviewStale(int(time.Now().Unix())) >= 0
		},
		"cash-drawer-adjustment": func() bool {
			store := cashdrawerclaim.NewMemoryCashDrawerAdjustmentStore()
			for index := range 8 {
				store.Save(cashdrawerclaim.NewCashDrawerAdjustment(fmt.Sprintf("cash-drawer-adjustment-%v", index), fmt.Sprintf("Sample cash drawer adjustment %v", index)))
			}
			flow := cashdrawerclaim.NewCashDrawerAdjustmentWorkflow(store, clockValue)
			if err := flow.Advance("cash-drawer-adjustment-0"); err != nil {
				return false
			}
			items := store.List()
			report := cashdrawerclaim.BuildCashDrawerAdjustmentReport("Cash Drawer Adjustment", items, clockValue)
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
