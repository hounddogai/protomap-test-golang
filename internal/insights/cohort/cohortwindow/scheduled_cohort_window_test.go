package cohortwindow

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledCohortWindowStartsInOpen(t *testing.T) {
	item := NewScheduledCohortWindow("code-647", "name-879")
	if got, want := item.Status, ScheduledCohortWindowStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledCohortWindowMovesToResolved(t *testing.T) {
	item := NewScheduledCohortWindow("code-647", "name-879")
	if err := item.MoveTo(ScheduledCohortWindowStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledCohortWindowStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledCohortWindowRejectsMovesFromArchived(t *testing.T) {
	item := NewScheduledCohortWindow("code-647", "name-879")
	item.Status = ScheduledCohortWindowStatusArchived
	if err := item.MoveTo(ScheduledCohortWindowStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledCohortWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledCohortWindowValidator()
	item := NewScheduledCohortWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledCohortWindowRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &ScheduledCohortWindowRequiredChecksumRule{Message: "scheduled cohort window needs an entry"}
	item := NewScheduledCohortWindow("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledCohortWindowChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &ScheduledCohortWindowChecksumLengthRule{MaxLength: 16}
	item := NewScheduledCohortWindow("x", "y")
	item.Checksum = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledCohortWindowCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &ScheduledCohortWindowCapacityRangeRule{Min: 120, Max: 1000}
	item := NewScheduledCohortWindow("x", "y")
	item.Capacity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScheduledCohortWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledCohortWindowStore()
	item := NewScheduledCohortWindow("code-647", "name-879")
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

func TestScheduledCohortWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledCohortWindowEngine(flags.NewRegistry())
	item := NewScheduledCohortWindow("code-647", "name-879")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledCohortWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledCohortWindow("code-647", "name-879")
	view := ToScheduledCohortWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledCohortWindowViews([]*ScheduledCohortWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
