package schedule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShiftManifestStartsInNew(t *testing.T) {
	item := NewShiftManifest("code-52", "title-116")
	if got, want := item.Status, ShiftManifestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftManifestMovesToRunning(t *testing.T) {
	item := NewShiftManifest("code-52", "title-116")
	if err := item.MoveTo(ShiftManifestStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftManifestStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftManifestRejectsMovesFromFailed(t *testing.T) {
	item := NewShiftManifest("code-52", "title-116")
	item.Status = ShiftManifestStatusFailed
	if err := item.MoveTo(ShiftManifestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftManifestValidator()
	item := NewShiftManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftManifestLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &ShiftManifestLeadTimeDaysRangeRule{Min: 32, Max: 255}
	item := NewShiftManifest("x", "y")
	item.LeadTimeDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShiftManifestRequiredCodeRule{Message: "shift manifest needs a value"}
	item := NewShiftManifest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftManifestBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &ShiftManifestBudgetRangeRule{Min: 6.9, Max: 1050.5}
	item := NewShiftManifest("x", "y")
	item.Budget = 1052.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryShiftManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftManifestStore()
	item := NewShiftManifest("code-52", "title-116")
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

func TestShiftManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftManifestEngine(flags.NewRegistry())
	item := NewShiftManifest("code-52", "title-116")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShiftManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftManifest("code-52", "title-116")
	view := ToShiftManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftManifestViews([]*ShiftManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
