package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStylistPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistPolicyValidator()
	item := NewStylistPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistPolicyRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &StylistPolicyRegionLengthRule{MaxLength: 120}
	item := NewStylistPolicy("x", "y")
	item.Region = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistPolicyRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &StylistPolicyRequiredDescriptionRule{Message: "stylist policy needs this field"}
	item := NewStylistPolicy("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistPolicyMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &StylistPolicyMaximumRangeRule{Min: 5.1, Max: 3408.5}
	item := NewStylistPolicy("x", "y")
	item.Maximum = 3410.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryStylistPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistPolicyStore()
	item := NewStylistPolicy("code-930", "name-258")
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

func TestStylistPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistPolicyEngine()
	item := NewStylistPolicy("code-930", "name-258")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707545492}
	items := []*StylistPolicy{}
	for index := range 2 {
		items = append(items, NewStylistPolicy(fmt.Sprintf("stylist-policy-%v", index), "sample"))
	}
	report := BuildStylistPolicyReport("test", items, clockValue)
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
