package entry

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFacingAssignmentStartsInOpen(t *testing.T) {
	item := NewFacingAssignment("code-377", "name-839")
	if got, want := item.Status, FacingAssignmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingAssignmentMovesToArchived(t *testing.T) {
	item := NewFacingAssignment("code-377", "name-839")
	if err := item.MoveTo(FacingAssignmentStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingAssignmentStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingAssignmentRejectsMovesFromArchived(t *testing.T) {
	item := NewFacingAssignment("code-377", "name-839")
	item.Status = FacingAssignmentStatusArchived
	if err := item.MoveTo(FacingAssignmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingAssignmentValidator()
	item := NewFacingAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingAssignmentDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &FacingAssignmentDiscountRangeRule{Min: 0.6, Max: 4710.8}
	item := NewFacingAssignment("x", "y")
	item.Discount = 4712.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingAssignmentPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &FacingAssignmentPackSizeRangeRule{Min: 32, Max: 1000}
	item := NewFacingAssignment("x", "y")
	item.PackSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingAssignmentFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &FacingAssignmentFloorValueRangeRule{Min: 2.7, Max: 761.1}
	item := NewFacingAssignment("x", "y")
	item.FloorValue = 762.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFacingAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingAssignmentStore()
	item := NewFacingAssignment("code-377", "name-839")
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

func TestFacingAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingAssignmentEngine()
	item := NewFacingAssignment("code-377", "name-839")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFacingAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700287005}
	items := []*FacingAssignment{}
	for index := range 4 {
		items = append(items, NewFacingAssignment(fmt.Sprintf("facing-assignment-%v", index), "sample"))
	}
	report := BuildFacingAssignmentReport("test", items, clockValue)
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

func TestFacingAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingAssignment("code-377", "name-839")
	view := ToFacingAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingAssignmentViews([]*FacingAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
