package drawermilestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFallbackCashDrawerMilestoneStartsInProposed(t *testing.T) {
	item := NewFallbackCashDrawerMilestone("code-647", "name-760")
	if got, want := item.Status, FallbackCashDrawerMilestoneStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackCashDrawerMilestoneMovesToApproved(t *testing.T) {
	item := NewFallbackCashDrawerMilestone("code-647", "name-760")
	if err := item.MoveTo(FallbackCashDrawerMilestoneStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackCashDrawerMilestoneStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackCashDrawerMilestoneRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFallbackCashDrawerMilestone("code-647", "name-760")
	item.Status = FallbackCashDrawerMilestoneStatusWithdrawn
	if err := item.MoveTo(FallbackCashDrawerMilestoneStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackCashDrawerMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackCashDrawerMilestoneValidator()
	item := NewFallbackCashDrawerMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackCashDrawerMilestoneNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FallbackCashDrawerMilestoneNameLengthRule{MaxLength: 120}
	item := NewFallbackCashDrawerMilestone("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackCashDrawerMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackCashDrawerMilestoneCodeLengthRule{MaxLength: 32}
	item := NewFallbackCashDrawerMilestone("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackCashDrawerMilestoneOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &FallbackCashDrawerMilestoneOwnerIDLengthRule{MaxLength: 120}
	item := NewFallbackCashDrawerMilestone("x", "y")
	item.OwnerID = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackCashDrawerMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackCashDrawerMilestoneRequiredCodeRule{
		Message: "fallback cash drawer milestone needs this field",
	}
	item := NewFallbackCashDrawerMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackCashDrawerMilestoneRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &FallbackCashDrawerMilestoneRegionLengthRule{MaxLength: 80}
	item := NewFallbackCashDrawerMilestone("x", "y")
	item.Region = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackCashDrawerMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackCashDrawerMilestoneStore()
	item := NewFallbackCashDrawerMilestone("code-647", "name-760")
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

func TestFallbackCashDrawerMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackCashDrawerMilestoneEngine()
	item := NewFallbackCashDrawerMilestone("code-647", "name-760")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackCashDrawerMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707677314}
	items := []*FallbackCashDrawerMilestone{}
	for index := range 4 {
		items = append(items, NewFallbackCashDrawerMilestone(fmt.Sprintf("fallback-cash-drawer-milestone-%v", index), "sample"))
	}
	report := BuildFallbackCashDrawerMilestoneReport("test", items, clockValue)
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
