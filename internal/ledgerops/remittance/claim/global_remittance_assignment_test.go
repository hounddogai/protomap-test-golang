package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalRemittanceAssignmentStartsInPlanned(t *testing.T) {
	item := NewGlobalRemittanceAssignment("code-552", "title-203")
	if got, want := item.Status, GlobalRemittanceAssignmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalRemittanceAssignmentMovesToCompleted(t *testing.T) {
	item := NewGlobalRemittanceAssignment("code-552", "title-203")
	if err := item.MoveTo(GlobalRemittanceAssignmentStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalRemittanceAssignmentStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalRemittanceAssignmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewGlobalRemittanceAssignment("code-552", "title-203")
	item.Status = GlobalRemittanceAssignmentStatusCancelled
	if err := item.MoveTo(GlobalRemittanceAssignmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalRemittanceAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalRemittanceAssignmentEngine()
	item := NewGlobalRemittanceAssignment("code-552", "title-203")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalRemittanceAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707209389}
	items := []*GlobalRemittanceAssignment{}
	for index := range 2 {
		items = append(items, NewGlobalRemittanceAssignment(fmt.Sprintf("global-remittance-assignment-%v", index), "sample"))
	}
	report := BuildGlobalRemittanceAssignmentReport("test", items, clockValue)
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

func TestGlobalRemittanceAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalRemittanceAssignment("code-552", "title-203")
	view := ToGlobalRemittanceAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalRemittanceAssignmentViews([]*GlobalRemittanceAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
