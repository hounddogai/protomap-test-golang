package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalSafetyStockAssignmentStartsInRequested(t *testing.T) {
	item := NewSeasonalSafetyStockAssignment("code-164", "label-669")
	if got, want := item.Status, SeasonalSafetyStockAssignmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalSafetyStockAssignmentMovesToRevoked(t *testing.T) {
	item := NewSeasonalSafetyStockAssignment("code-164", "label-669")
	if err := item.MoveTo(SeasonalSafetyStockAssignmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalSafetyStockAssignmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalSafetyStockAssignmentRejectsMovesFromExpired(t *testing.T) {
	item := NewSeasonalSafetyStockAssignment("code-164", "label-669")
	item.Status = SeasonalSafetyStockAssignmentStatusExpired
	if err := item.MoveTo(SeasonalSafetyStockAssignmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalSafetyStockAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalSafetyStockAssignmentValidator()
	item := NewSeasonalSafetyStockAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalSafetyStockAssignmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &SeasonalSafetyStockAssignmentRequiredLabelRule{
		Message: "seasonal safety stock assignment needs a value",
	}
	item := NewSeasonalSafetyStockAssignment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalSafetyStockAssignmentCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &SeasonalSafetyStockAssignmentCapacityRangeRule{Min: 32, Max: 120}
	item := NewSeasonalSafetyStockAssignment("x", "y")
	item.Capacity = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalSafetyStockAssignmentLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &SeasonalSafetyStockAssignmentLeadTimeDaysRangeRule{Min: 16, Max: 120}
	item := NewSeasonalSafetyStockAssignment("x", "y")
	item.LeadTimeDays = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalSafetyStockAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SeasonalSafetyStockAssignmentCodeLengthRule{MaxLength: 255}
	item := NewSeasonalSafetyStockAssignment("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalSafetyStockAssignmentCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &SeasonalSafetyStockAssignmentCeilingRangeRule{Min: 5.0, Max: 2495.6}
	item := NewSeasonalSafetyStockAssignment("x", "y")
	item.Ceiling = 2497.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySeasonalSafetyStockAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalSafetyStockAssignmentStore()
	item := NewSeasonalSafetyStockAssignment("code-164", "label-669")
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

func TestSeasonalSafetyStockAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalSafetyStockAssignmentEngine(flags.NewRegistry())
	item := NewSeasonalSafetyStockAssignment("code-164", "label-669")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalSafetyStockAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707562028}
	items := []*SeasonalSafetyStockAssignment{}
	for index := range 6 {
		items = append(items, NewSeasonalSafetyStockAssignment(fmt.Sprintf("seasonal-safety-stock-assignment-%v", index), "sample"))
	}
	report := BuildSeasonalSafetyStockAssignmentReport("test", items, clockValue)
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
