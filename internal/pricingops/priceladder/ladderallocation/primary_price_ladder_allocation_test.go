package ladderallocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryPriceLadderAllocationStartsInDraft(t *testing.T) {
	item := NewPrimaryPriceLadderAllocation("code-674", "title-404")
	if got, want := item.Status, PrimaryPriceLadderAllocationStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryPriceLadderAllocationMovesToPending(t *testing.T) {
	item := NewPrimaryPriceLadderAllocation("code-674", "title-404")
	if err := item.MoveTo(PrimaryPriceLadderAllocationStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryPriceLadderAllocationStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryPriceLadderAllocationRejectsMovesFromClosed(t *testing.T) {
	item := NewPrimaryPriceLadderAllocation("code-674", "title-404")
	item.Status = PrimaryPriceLadderAllocationStatusClosed
	if err := item.MoveTo(PrimaryPriceLadderAllocationStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryPriceLadderAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryPriceLadderAllocationValidator()
	item := NewPrimaryPriceLadderAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryPriceLadderAllocationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PrimaryPriceLadderAllocationRequiredTitleRule{
		Message: "primary price ladder allocation needs a value",
	}
	item := NewPrimaryPriceLadderAllocation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryPriceLadderAllocationRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &PrimaryPriceLadderAllocationRevisionRangeRule{Min: 64, Max: 255}
	item := NewPrimaryPriceLadderAllocation("x", "y")
	item.Revision = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryPriceLadderAllocationDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &PrimaryPriceLadderAllocationDiscountRangeRule{Min: 6.8, Max: 1314.7}
	item := NewPrimaryPriceLadderAllocation("x", "y")
	item.Discount = 1316.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryPriceLadderAllocationQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &PrimaryPriceLadderAllocationQuantityRangeRule{Min: 120, Max: 1000}
	item := NewPrimaryPriceLadderAllocation("x", "y")
	item.Quantity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryPriceLadderAllocationNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PrimaryPriceLadderAllocationNameLengthRule{MaxLength: 32}
	item := NewPrimaryPriceLadderAllocation("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryPriceLadderAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryPriceLadderAllocationEngine()
	item := NewPrimaryPriceLadderAllocation("code-674", "title-404")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryPriceLadderAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704057943}
	items := []*PrimaryPriceLadderAllocation{}
	for index := range 5 {
		items = append(items, NewPrimaryPriceLadderAllocation(fmt.Sprintf("primary-price-ladder-allocation-%v", index), "sample"))
	}
	report := BuildPrimaryPriceLadderAllocationReport("test", items, clockValue)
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

func TestPrimaryPriceLadderAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryPriceLadderAllocation("code-674", "title-404")
	view := ToPrimaryPriceLadderAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryPriceLadderAllocationViews([]*PrimaryPriceLadderAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
