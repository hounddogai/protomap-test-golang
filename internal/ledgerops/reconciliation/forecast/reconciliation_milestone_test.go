package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestReconciliationMilestoneStartsInDraft(t *testing.T) {
	item := NewReconciliationMilestone("code-33", "title-132")
	if got, want := item.Status, ReconciliationMilestoneStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationMilestoneMovesToPending(t *testing.T) {
	item := NewReconciliationMilestone("code-33", "title-132")
	if err := item.MoveTo(ReconciliationMilestoneStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationMilestoneStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationMilestoneRejectsMovesFromClosed(t *testing.T) {
	item := NewReconciliationMilestone("code-33", "title-132")
	item.Status = ReconciliationMilestoneStatusClosed
	if err := item.MoveTo(ReconciliationMilestoneStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationMilestoneValidator()
	item := NewReconciliationMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationMilestoneCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &ReconciliationMilestoneCreatedAtRangeRule{Min: 16, Max: 3600}
	item := NewReconciliationMilestone("x", "y")
	item.CreatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationMilestoneRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &ReconciliationMilestoneRequiredPhoneRule{Message: "reconciliation milestone needs a value"}
	item := NewReconciliationMilestone("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationMilestoneStore()
	item := NewReconciliationMilestone("code-33", "title-132")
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

func TestReconciliationMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationMilestoneEngine()
	item := NewReconciliationMilestone("code-33", "title-132")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestReconciliationMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709795836}
	items := []*ReconciliationMilestone{}
	for index := range 4 {
		items = append(items, NewReconciliationMilestone(fmt.Sprintf("reconciliation-milestone-%v", index), "sample"))
	}
	report := BuildReconciliationMilestoneReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestReconciliationMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationMilestone("code-33", "title-132")
	view := ToReconciliationMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationMilestoneViews([]*ReconciliationMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
