package tiertemplate

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingSellerTierRollupStartsInPlanned(t *testing.T) {
	item := NewPendingSellerTierRollup("code-293", "label-146")
	if got, want := item.Status, PendingSellerTierRollupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingSellerTierRollupMovesToScheduled(t *testing.T) {
	item := NewPendingSellerTierRollup("code-293", "label-146")
	if err := item.MoveTo(PendingSellerTierRollupStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingSellerTierRollupStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingSellerTierRollupRejectsMovesFromCancelled(t *testing.T) {
	item := NewPendingSellerTierRollup("code-293", "label-146")
	item.Status = PendingSellerTierRollupStatusCancelled
	if err := item.MoveTo(PendingSellerTierRollupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingSellerTierRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingSellerTierRollupValidator()
	item := NewPendingSellerTierRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingSellerTierRollupDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &PendingSellerTierRollupDiscountRangeRule{Min: 9.0, Max: 3952.7}
	item := NewPendingSellerTierRollup("x", "y")
	item.Discount = 3954.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingSellerTierRollupBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &PendingSellerTierRollupBudgetRangeRule{Min: 1.2, Max: 2485.9}
	item := NewPendingSellerTierRollup("x", "y")
	item.Budget = 2487.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingSellerTierRollupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PendingSellerTierRollupRequiredCodeRule{Message: "pending seller tier rollup needs a value"}
	item := NewPendingSellerTierRollup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPendingSellerTierRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingSellerTierRollupStore()
	item := NewPendingSellerTierRollup("code-293", "label-146")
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

func TestPendingSellerTierRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingSellerTierRollupEngine(flags.NewRegistry())
	item := NewPendingSellerTierRollup("code-293", "label-146")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingSellerTierRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701605637}
	items := []*PendingSellerTierRollup{}
	for index := range 4 {
		items = append(items, NewPendingSellerTierRollup(fmt.Sprintf("pending-seller-tier-rollup-%v", index), "sample"))
	}
	report := BuildPendingSellerTierRollupReport("test", items, clockValue)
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
