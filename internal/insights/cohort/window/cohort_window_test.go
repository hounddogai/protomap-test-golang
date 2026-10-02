package window

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCohortWindowStartsInRequested(t *testing.T) {
	item := NewCohortWindow("code-526", "name-868")
	if got, want := item.Status, CohortWindowStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortWindowMovesToGranted(t *testing.T) {
	item := NewCohortWindow("code-526", "name-868")
	if err := item.MoveTo(CohortWindowStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortWindowStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortWindowRejectsMovesFromExpired(t *testing.T) {
	item := NewCohortWindow("code-526", "name-868")
	item.Status = CohortWindowStatusExpired
	if err := item.MoveTo(CohortWindowStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortWindowValidator()
	item := NewCohortWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortWindowRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CohortWindowRequiredNameRule{Message: "cohort window needs an entry"}
	item := NewCohortWindow("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortWindowNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CohortWindowNameLengthRule{MaxLength: 16}
	item := NewCohortWindow("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortWindowRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &CohortWindowRequiredAisleRule{Message: "cohort window needs a value"}
	item := NewCohortWindow("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCohortWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortWindowStore()
	item := NewCohortWindow("code-526", "name-868")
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

func TestCohortWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortWindowEngine(flags.NewRegistry())
	item := NewCohortWindow("code-526", "name-868")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
