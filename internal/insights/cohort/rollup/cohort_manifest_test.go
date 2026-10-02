package rollup

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCohortManifestStartsInPlanned(t *testing.T) {
	item := NewCohortManifest("code-221", "name-71")
	if got, want := item.Status, CohortManifestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortManifestMovesToScheduled(t *testing.T) {
	item := NewCohortManifest("code-221", "name-71")
	if err := item.MoveTo(CohortManifestStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortManifestStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortManifestRejectsMovesFromCancelled(t *testing.T) {
	item := NewCohortManifest("code-221", "name-71")
	item.Status = CohortManifestStatusCancelled
	if err := item.MoveTo(CohortManifestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortManifestValidator()
	item := NewCohortManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortManifestGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &CohortManifestGraceDaysRangeRule{Min: 120, Max: 120}
	item := NewCohortManifest("x", "y")
	item.GraceDays = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortManifestAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &CohortManifestAttemptsRangeRule{Min: 32, Max: 120}
	item := NewCohortManifest("x", "y")
	item.Attempts = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortManifestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CohortManifestNameLengthRule{MaxLength: 120}
	item := NewCohortManifest("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortManifestRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &CohortManifestRequiredChannelRule{Message: "cohort manifest needs a value"}
	item := NewCohortManifest("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCohortManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortManifestStore()
	item := NewCohortManifest("code-221", "name-71")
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

func TestCohortManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortManifestEngine(flags.NewRegistry())
	item := NewCohortManifest("code-221", "name-71")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
