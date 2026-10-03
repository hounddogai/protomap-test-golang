package holdplan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestManualPayoutHoldAssignmentStartsInOpen(t *testing.T) {
	item := NewManualPayoutHoldAssignment("code-300", "title-535")
	if got, want := item.Status, ManualPayoutHoldAssignmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualPayoutHoldAssignmentMovesToReopened(t *testing.T) {
	item := NewManualPayoutHoldAssignment("code-300", "title-535")
	if err := item.MoveTo(ManualPayoutHoldAssignmentStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualPayoutHoldAssignmentStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualPayoutHoldAssignmentRejectsMovesFromArchived(t *testing.T) {
	item := NewManualPayoutHoldAssignment("code-300", "title-535")
	item.Status = ManualPayoutHoldAssignmentStatusArchived
	if err := item.MoveTo(ManualPayoutHoldAssignmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryManualPayoutHoldAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualPayoutHoldAssignmentStore()
	item := NewManualPayoutHoldAssignment("code-300", "title-535")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestManualPayoutHoldAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701338688}
	items := []*ManualPayoutHoldAssignment{}
	for index := range 6 {
		items = append(items, NewManualPayoutHoldAssignment(fmt.Sprintf("manual-payout-hold-assignment-%v", index), "sample"))
	}
	report := BuildManualPayoutHoldAssignmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestManualPayoutHoldAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualPayoutHoldAssignment("code-300", "title-535")
	view := ToManualPayoutHoldAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualPayoutHoldAssignmentViews([]*ManualPayoutHoldAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
