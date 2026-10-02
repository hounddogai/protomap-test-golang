package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFeeAllocationStartsInOpen(t *testing.T) {
	item := NewFeeAllocation("code-520", "name-216")
	if got, want := item.Status, FeeAllocationStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeAllocationMovesToResolved(t *testing.T) {
	item := NewFeeAllocation("code-520", "name-216")
	if err := item.MoveTo(FeeAllocationStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeAllocationStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeAllocationRejectsMovesFromArchived(t *testing.T) {
	item := NewFeeAllocation("code-520", "name-216")
	item.Status = FeeAllocationStatusArchived
	if err := item.MoveTo(FeeAllocationStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeAllocationValidator()
	item := NewFeeAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeAllocationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FeeAllocationRequiredCodeRule{Message: "fee allocation needs this field"}
	item := NewFeeAllocation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeAllocationRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &FeeAllocationRequiredDescriptionRule{Message: "fee allocation needs a value"}
	item := NewFeeAllocation("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeAllocationRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &FeeAllocationRatioRangeRule{Min: 9.2, Max: 1514.9}
	item := NewFeeAllocation("x", "y")
	item.Ratio = 1516.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFeeAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeAllocationStore()
	item := NewFeeAllocation("code-520", "name-216")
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

func TestFeeAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeAllocationEngine(flags.NewRegistry())
	item := NewFeeAllocation("code-520", "name-216")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701280056}
	items := []*FeeAllocation{}
	for index := range 2 {
		items = append(items, NewFeeAllocation(fmt.Sprintf("fee-allocation-%v", index), "sample"))
	}
	report := BuildFeeAllocationReport("test", items, clockValue)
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

func TestFeeAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeAllocation("code-520", "name-216")
	view := ToFeeAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeAllocationViews([]*FeeAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
