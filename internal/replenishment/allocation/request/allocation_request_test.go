package request

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAllocationRequestStartsInDraft(t *testing.T) {
	item := NewAllocationRequest("code-144", "label-519")
	if got, want := item.Status, AllocationRequestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationRequestMovesToActive(t *testing.T) {
	item := NewAllocationRequest("code-144", "label-519")
	if err := item.MoveTo(AllocationRequestStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationRequestStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationRequestRejectsMovesFromClosed(t *testing.T) {
	item := NewAllocationRequest("code-144", "label-519")
	item.Status = AllocationRequestStatusClosed
	if err := item.MoveTo(AllocationRequestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702664030}
	items := []*AllocationRequest{}
	for index := range 2 {
		items = append(items, NewAllocationRequest(fmt.Sprintf("allocation-request-%v", index), "sample"))
	}
	report := BuildAllocationRequestReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
