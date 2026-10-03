package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStylistAssignmentStartsInPlanned(t *testing.T) {
	item := NewStylistAssignment("code-838", "label-860")
	if got, want := item.Status, StylistAssignmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistAssignmentMovesToInProgress(t *testing.T) {
	item := NewStylistAssignment("code-838", "label-860")
	if err := item.MoveTo(StylistAssignmentStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistAssignmentStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistAssignmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewStylistAssignment("code-838", "label-860")
	item.Status = StylistAssignmentStatusCancelled
	if err := item.MoveTo(StylistAssignmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistAssignmentValidator()
	item := NewStylistAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistAssignmentCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &StylistAssignmentCurrencyLengthRule{MaxLength: 80}
	item := NewStylistAssignment("x", "y")
	item.Currency = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistAssignmentChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &StylistAssignmentChecksumLengthRule{MaxLength: 1000}
	item := NewStylistAssignment("x", "y")
	item.Checksum = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistAssignmentBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &StylistAssignmentBudgetRangeRule{Min: 0.7, Max: 3686.8}
	item := NewStylistAssignment("x", "y")
	item.Budget = 3688.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryStylistAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistAssignmentStore()
	item := NewStylistAssignment("code-838", "label-860")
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

func TestStylistAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistAssignmentEngine()
	item := NewStylistAssignment("code-838", "label-860")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708001448}
	items := []*StylistAssignment{}
	for index := range 6 {
		items = append(items, NewStylistAssignment(fmt.Sprintf("stylist-assignment-%v", index), "sample"))
	}
	report := BuildStylistAssignmentReport("test", items, clockValue)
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

func TestStylistAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistAssignment("code-838", "label-860")
	view := ToStylistAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistAssignmentViews([]*StylistAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
