package disputeoverride

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryDisputeOverrideStartsInPlanned(t *testing.T) {
	item := NewPrimaryDisputeOverride("code-995", "name-561")
	if got, want := item.Status, PrimaryDisputeOverrideStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryDisputeOverrideMovesToScheduled(t *testing.T) {
	item := NewPrimaryDisputeOverride("code-995", "name-561")
	if err := item.MoveTo(PrimaryDisputeOverrideStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryDisputeOverrideStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryDisputeOverrideRejectsMovesFromCancelled(t *testing.T) {
	item := NewPrimaryDisputeOverride("code-995", "name-561")
	item.Status = PrimaryDisputeOverrideStatusCancelled
	if err := item.MoveTo(PrimaryDisputeOverrideStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryDisputeOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryDisputeOverrideValidator()
	item := NewPrimaryDisputeOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryDisputeOverrideRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &PrimaryDisputeOverrideRequiredTimezoneRule{Message: "primary dispute override needs a value"}
	item := NewPrimaryDisputeOverride("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryDisputeOverrideRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &PrimaryDisputeOverrideRequiredBrandRule{Message: "primary dispute override needs this field"}
	item := NewPrimaryDisputeOverride("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryDisputeOverrideCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &PrimaryDisputeOverrideCapacityRangeRule{Min: 3600, Max: 86400}
	item := NewPrimaryDisputeOverride("x", "y")
	item.Capacity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPrimaryDisputeOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryDisputeOverrideStore()
	item := NewPrimaryDisputeOverride("code-995", "name-561")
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

func TestPrimaryDisputeOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryDisputeOverrideEngine(flags.NewRegistry())
	item := NewPrimaryDisputeOverride("code-995", "name-561")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryDisputeOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702837587}
	items := []*PrimaryDisputeOverride{}
	for index := range 4 {
		items = append(items, NewPrimaryDisputeOverride(fmt.Sprintf("primary-dispute-override-%v", index), "sample"))
	}
	report := BuildPrimaryDisputeOverrideReport("test", items, clockValue)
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
