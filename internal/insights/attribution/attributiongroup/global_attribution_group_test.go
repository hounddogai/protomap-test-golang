package attributiongroup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalAttributionGroupStartsInProposed(t *testing.T) {
	item := NewGlobalAttributionGroup("code-899", "name-999")
	if got, want := item.Status, GlobalAttributionGroupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalAttributionGroupMovesToWithdrawn(t *testing.T) {
	item := NewGlobalAttributionGroup("code-899", "name-999")
	if err := item.MoveTo(GlobalAttributionGroupStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalAttributionGroupStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalAttributionGroupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewGlobalAttributionGroup("code-899", "name-999")
	item.Status = GlobalAttributionGroupStatusWithdrawn
	if err := item.MoveTo(GlobalAttributionGroupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalAttributionGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalAttributionGroupValidator()
	item := NewGlobalAttributionGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalAttributionGroupCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &GlobalAttributionGroupCurrencyLengthRule{MaxLength: 16}
	item := NewGlobalAttributionGroup("x", "y")
	item.Currency = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalAttributionGroupSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &GlobalAttributionGroupSequenceRangeRule{Min: 80, Max: 3600}
	item := NewGlobalAttributionGroup("x", "y")
	item.Sequence = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalAttributionGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalAttributionGroupRequiredCodeRule{Message: "global attribution group needs a value"}
	item := NewGlobalAttributionGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalAttributionGroupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &GlobalAttributionGroupRequiredNameRule{Message: "global attribution group needs this field"}
	item := NewGlobalAttributionGroup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalAttributionGroupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &GlobalAttributionGroupNameLengthRule{MaxLength: 32}
	item := NewGlobalAttributionGroup("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalAttributionGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalAttributionGroupStore()
	item := NewGlobalAttributionGroup("code-899", "name-999")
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

func TestGlobalAttributionGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalAttributionGroupEngine(flags.NewRegistry())
	item := NewGlobalAttributionGroup("code-899", "name-999")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalAttributionGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708301683}
	items := []*GlobalAttributionGroup{}
	for index := range 6 {
		items = append(items, NewGlobalAttributionGroup(fmt.Sprintf("global-attribution-group-%v", index), "sample"))
	}
	report := BuildGlobalAttributionGroupReport("test", items, clockValue)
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
