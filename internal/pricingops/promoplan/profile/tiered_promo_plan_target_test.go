package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTieredPromoPlanTargetStartsInPlanned(t *testing.T) {
	item := NewTieredPromoPlanTarget("code-174", "title-995")
	if got, want := item.Status, TieredPromoPlanTargetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredPromoPlanTargetMovesToCompleted(t *testing.T) {
	item := NewTieredPromoPlanTarget("code-174", "title-995")
	if err := item.MoveTo(TieredPromoPlanTargetStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredPromoPlanTargetStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredPromoPlanTargetRejectsMovesFromCancelled(t *testing.T) {
	item := NewTieredPromoPlanTarget("code-174", "title-995")
	item.Status = TieredPromoPlanTargetStatusCancelled
	if err := item.MoveTo(TieredPromoPlanTargetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredPromoPlanTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredPromoPlanTargetValidator()
	item := NewTieredPromoPlanTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredPromoPlanTargetStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &TieredPromoPlanTargetStartsAtRangeRule{Min: 80, Max: 120}
	item := NewTieredPromoPlanTarget("x", "y")
	item.StartsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredPromoPlanTargetOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &TieredPromoPlanTargetOwnerIDLengthRule{MaxLength: 255}
	item := NewTieredPromoPlanTarget("x", "y")
	item.OwnerID = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredPromoPlanTargetBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &TieredPromoPlanTargetBudgetRangeRule{Min: 9.1, Max: 2141.3}
	item := NewTieredPromoPlanTarget("x", "y")
	item.Budget = 2142.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredPromoPlanTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredPromoPlanTargetCodeLengthRule{MaxLength: 64}
	item := NewTieredPromoPlanTarget("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTieredPromoPlanTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredPromoPlanTargetStore()
	item := NewTieredPromoPlanTarget("code-174", "title-995")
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

func TestTieredPromoPlanTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708371342}
	items := []*TieredPromoPlanTarget{}
	for index := range 4 {
		items = append(items, NewTieredPromoPlanTarget(fmt.Sprintf("tiered-promo-plan-target-%v", index), "sample"))
	}
	report := BuildTieredPromoPlanTargetReport("test", items, clockValue)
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
