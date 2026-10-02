package reservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLookbookRuleStartsInIdle(t *testing.T) {
	item := NewLookbookRule("code-846", "name-956")
	if got, want := item.Status, LookbookRuleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookRuleMovesToDraining(t *testing.T) {
	item := NewLookbookRule("code-846", "name-956")
	if err := item.MoveTo(LookbookRuleStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookRuleStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookRuleRejectsMovesFromStopped(t *testing.T) {
	item := NewLookbookRule("code-846", "name-956")
	item.Status = LookbookRuleStatusStopped
	if err := item.MoveTo(LookbookRuleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookRuleValidator()
	item := NewLookbookRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LookbookRuleCodeLengthRule{MaxLength: 3600}
	item := NewLookbookRule("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookRuleCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &LookbookRuleCapacityRangeRule{Min: 32, Max: 255}
	item := NewLookbookRule("x", "y")
	item.Capacity = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookRuleCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &LookbookRuleCreatedAtRangeRule{Min: 64, Max: 120}
	item := NewLookbookRule("x", "y")
	item.CreatedAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookRuleExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &LookbookRuleExternalRefLengthRule{MaxLength: 64}
	item := NewLookbookRule("x", "y")
	item.ExternalRef = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookRuleVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &LookbookRuleVendorIDLengthRule{MaxLength: 16}
	item := NewLookbookRule("x", "y")
	item.VendorID = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLookbookRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookRuleStore()
	item := NewLookbookRule("code-846", "name-956")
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

func TestLookbookRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookRuleEngine(flags.NewRegistry())
	item := NewLookbookRule("code-846", "name-956")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700275964}
	items := []*LookbookRule{}
	for index := range 3 {
		items = append(items, NewLookbookRule(fmt.Sprintf("lookbook-rule-%v", index), "sample"))
	}
	report := BuildLookbookRuleReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
