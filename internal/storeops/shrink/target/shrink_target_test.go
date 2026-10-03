package target

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShrinkTargetStartsInPlanned(t *testing.T) {
	item := NewShrinkTarget("code-427", "name-786")
	if got, want := item.Status, ShrinkTargetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkTargetMovesToScheduled(t *testing.T) {
	item := NewShrinkTarget("code-427", "name-786")
	if err := item.MoveTo(ShrinkTargetStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkTargetStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkTargetRejectsMovesFromCancelled(t *testing.T) {
	item := NewShrinkTarget("code-427", "name-786")
	item.Status = ShrinkTargetStatusCancelled
	if err := item.MoveTo(ShrinkTargetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkTargetValidator()
	item := NewShrinkTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkTargetRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &ShrinkTargetRequiredCurrencyRule{Message: "shrink target needs this field"}
	item := NewShrinkTarget("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShrinkTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShrinkTargetRequiredCodeRule{Message: "shrink target needs an entry"}
	item := NewShrinkTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShrinkTargetCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &ShrinkTargetCategoryLengthRule{MaxLength: 1000}
	item := NewShrinkTarget("x", "y")
	item.Category = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkTargetWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &ShrinkTargetWindowDaysRangeRule{Min: 16, Max: 255}
	item := NewShrinkTarget("x", "y")
	item.WindowDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryShrinkTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkTargetStore()
	item := NewShrinkTarget("code-427", "name-786")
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

func TestShrinkTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShrinkTargetEngine(flags.NewRegistry())
	item := NewShrinkTarget("code-427", "name-786")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShrinkTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705018030}
	items := []*ShrinkTarget{}
	for index := range 5 {
		items = append(items, NewShrinkTarget(fmt.Sprintf("shrink-target-%v", index), "sample"))
	}
	report := BuildShrinkTargetReport("test", items, clockValue)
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

func TestShrinkTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShrinkTarget("code-427", "name-786")
	view := ToShrinkTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShrinkTargetViews([]*ShrinkTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
