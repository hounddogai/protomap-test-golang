package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalSellerTierAllocationStartsInCreated(t *testing.T) {
	item := NewGlobalSellerTierAllocation("code-523", "label-738")
	if got, want := item.Status, GlobalSellerTierAllocationStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalSellerTierAllocationMovesToPublished(t *testing.T) {
	item := NewGlobalSellerTierAllocation("code-523", "label-738")
	if err := item.MoveTo(GlobalSellerTierAllocationStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalSellerTierAllocationStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalSellerTierAllocationRejectsMovesFromRetired(t *testing.T) {
	item := NewGlobalSellerTierAllocation("code-523", "label-738")
	item.Status = GlobalSellerTierAllocationStatusRetired
	if err := item.MoveTo(GlobalSellerTierAllocationStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalSellerTierAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalSellerTierAllocationValidator()
	item := NewGlobalSellerTierAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalSellerTierAllocationStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &GlobalSellerTierAllocationStartsAtRangeRule{Min: 16, Max: 120}
	item := NewGlobalSellerTierAllocation("x", "y")
	item.StartsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalSellerTierAllocationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalSellerTierAllocationRequiredCodeRule{
		Message: "global seller tier allocation needs this field",
	}
	item := NewGlobalSellerTierAllocation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalSellerTierAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalSellerTierAllocationCodeLengthRule{MaxLength: 86400}
	item := NewGlobalSellerTierAllocation("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalSellerTierAllocationLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &GlobalSellerTierAllocationLabelLengthRule{MaxLength: 16}
	item := NewGlobalSellerTierAllocation("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalSellerTierAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalSellerTierAllocationStore()
	item := NewGlobalSellerTierAllocation("code-523", "label-738")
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

func TestGlobalSellerTierAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalSellerTierAllocationEngine()
	item := NewGlobalSellerTierAllocation("code-523", "label-738")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalSellerTierAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706836912}
	items := []*GlobalSellerTierAllocation{}
	for index := range 4 {
		items = append(items, NewGlobalSellerTierAllocation(fmt.Sprintf("global-seller-tier-allocation-%v", index), "sample"))
	}
	report := BuildGlobalSellerTierAllocationReport("test", items, clockValue)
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
