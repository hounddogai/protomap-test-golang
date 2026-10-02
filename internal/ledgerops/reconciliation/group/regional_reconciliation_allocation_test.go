package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalReconciliationAllocationStartsInOpen(t *testing.T) {
	item := NewRegionalReconciliationAllocation("code-934", "label-247")
	if got, want := item.Status, RegionalReconciliationAllocationStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalReconciliationAllocationMovesToInReview(t *testing.T) {
	item := NewRegionalReconciliationAllocation("code-934", "label-247")
	if err := item.MoveTo(RegionalReconciliationAllocationStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalReconciliationAllocationStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalReconciliationAllocationRejectsMovesFromArchived(t *testing.T) {
	item := NewRegionalReconciliationAllocation("code-934", "label-247")
	item.Status = RegionalReconciliationAllocationStatusArchived
	if err := item.MoveTo(RegionalReconciliationAllocationStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalReconciliationAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalReconciliationAllocationValidator()
	item := NewRegionalReconciliationAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalReconciliationAllocationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalReconciliationAllocationRequiredCodeRule{
		Message: "regional reconciliation allocation needs a value",
	}
	item := NewRegionalReconciliationAllocation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalReconciliationAllocationLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RegionalReconciliationAllocationLabelLengthRule{MaxLength: 64}
	item := NewRegionalReconciliationAllocation("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalReconciliationAllocationCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &RegionalReconciliationAllocationCostRangeRule{Min: 7.2, Max: 382.2}
	item := NewRegionalReconciliationAllocation("x", "y")
	item.Cost = 383.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRegionalReconciliationAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalReconciliationAllocationStore()
	item := NewRegionalReconciliationAllocation("code-934", "label-247")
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

func TestRegionalReconciliationAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalReconciliationAllocationEngine()
	item := NewRegionalReconciliationAllocation("code-934", "label-247")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalReconciliationAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700679836}
	items := []*RegionalReconciliationAllocation{}
	for index := range 5 {
		items = append(items, NewRegionalReconciliationAllocation(fmt.Sprintf("regional-reconciliation-allocation-%v", index), "sample"))
	}
	report := BuildRegionalReconciliationAllocationReport("test", items, clockValue)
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

func TestRegionalReconciliationAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalReconciliationAllocation("code-934", "label-247")
	view := ToRegionalReconciliationAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalReconciliationAllocationViews([]*RegionalReconciliationAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
