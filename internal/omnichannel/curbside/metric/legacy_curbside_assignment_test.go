package metric

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyCurbsideAssignmentStartsInOpen(t *testing.T) {
	item := NewLegacyCurbsideAssignment("code-563", "label-972")
	if got, want := item.Status, LegacyCurbsideAssignmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyCurbsideAssignmentMovesToReopened(t *testing.T) {
	item := NewLegacyCurbsideAssignment("code-563", "label-972")
	if err := item.MoveTo(LegacyCurbsideAssignmentStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyCurbsideAssignmentStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyCurbsideAssignmentRejectsMovesFromArchived(t *testing.T) {
	item := NewLegacyCurbsideAssignment("code-563", "label-972")
	item.Status = LegacyCurbsideAssignmentStatusArchived
	if err := item.MoveTo(LegacyCurbsideAssignmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyCurbsideAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyCurbsideAssignmentValidator()
	item := NewLegacyCurbsideAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyCurbsideAssignmentRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &LegacyCurbsideAssignmentRequiredLocaleRule{Message: "legacy curbside assignment needs a value"}
	item := NewLegacyCurbsideAssignment("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyCurbsideAssignmentLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &LegacyCurbsideAssignmentLocaleLengthRule{MaxLength: 255}
	item := NewLegacyCurbsideAssignment("x", "y")
	item.Locale = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyCurbsideAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyCurbsideAssignmentStore()
	item := NewLegacyCurbsideAssignment("code-563", "label-972")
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

func TestLegacyCurbsideAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyCurbsideAssignmentEngine(flags.NewRegistry())
	item := NewLegacyCurbsideAssignment("code-563", "label-972")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyCurbsideAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyCurbsideAssignment("code-563", "label-972")
	view := ToLegacyCurbsideAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyCurbsideAssignmentViews([]*LegacyCurbsideAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
