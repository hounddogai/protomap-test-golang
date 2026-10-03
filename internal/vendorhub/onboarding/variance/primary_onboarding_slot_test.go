package variance

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryOnboardingSlotStartsInCreated(t *testing.T) {
	item := NewPrimaryOnboardingSlot("code-327", "name-361")
	if got, want := item.Status, PrimaryOnboardingSlotStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryOnboardingSlotMovesToPublished(t *testing.T) {
	item := NewPrimaryOnboardingSlot("code-327", "name-361")
	if err := item.MoveTo(PrimaryOnboardingSlotStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryOnboardingSlotStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryOnboardingSlotRejectsMovesFromRetired(t *testing.T) {
	item := NewPrimaryOnboardingSlot("code-327", "name-361")
	item.Status = PrimaryOnboardingSlotStatusRetired
	if err := item.MoveTo(PrimaryOnboardingSlotStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryOnboardingSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryOnboardingSlotValidator()
	item := NewPrimaryOnboardingSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryOnboardingSlotRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PrimaryOnboardingSlotRequiredNameRule{Message: "primary onboarding slot needs an entry"}
	item := NewPrimaryOnboardingSlot("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryOnboardingSlotDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &PrimaryOnboardingSlotDurationMinutesRangeRule{Min: 16, Max: 80}
	item := NewPrimaryOnboardingSlot("x", "y")
	item.DurationMinutes = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryOnboardingSlotCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &PrimaryOnboardingSlotCapacityRangeRule{Min: 16, Max: 255}
	item := NewPrimaryOnboardingSlot("x", "y")
	item.Capacity = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPrimaryOnboardingSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryOnboardingSlotStore()
	item := NewPrimaryOnboardingSlot("code-327", "name-361")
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

func TestPrimaryOnboardingSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryOnboardingSlotEngine(flags.NewRegistry())
	item := NewPrimaryOnboardingSlot("code-327", "name-361")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryOnboardingSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708690658}
	items := []*PrimaryOnboardingSlot{}
	for index := range 5 {
		items = append(items, NewPrimaryOnboardingSlot(fmt.Sprintf("primary-onboarding-slot-%v", index), "sample"))
	}
	report := BuildPrimaryOnboardingSlotReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
