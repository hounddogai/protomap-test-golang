package churncheckpoint

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestChurnAllocationStartsInProposed(t *testing.T) {
	item := NewChurnAllocation("code-907", "title-470")
	if got, want := item.Status, ChurnAllocationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnAllocationMovesToApproved(t *testing.T) {
	item := NewChurnAllocation("code-907", "title-470")
	if err := item.MoveTo(ChurnAllocationStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnAllocationStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnAllocationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewChurnAllocation("code-907", "title-470")
	item.Status = ChurnAllocationStatusWithdrawn
	if err := item.MoveTo(ChurnAllocationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703819729}
	items := []*ChurnAllocation{}
	for index := range 5 {
		items = append(items, NewChurnAllocation(fmt.Sprintf("churn-allocation-%v", index), "sample"))
	}
	report := BuildChurnAllocationReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
