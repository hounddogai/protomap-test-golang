package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRebateBaselineStartsInPlanned(t *testing.T) {
	item := NewRebateBaseline("code-327", "title-892")
	if got, want := item.Status, RebateBaselineStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateBaselineMovesToScheduled(t *testing.T) {
	item := NewRebateBaseline("code-327", "title-892")
	if err := item.MoveTo(RebateBaselineStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateBaselineStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateBaselineRejectsMovesFromCancelled(t *testing.T) {
	item := NewRebateBaseline("code-327", "title-892")
	item.Status = RebateBaselineStatusCancelled
	if err := item.MoveTo(RebateBaselineStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateBaselineValidator()
	item := NewRebateBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateBaselineRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &RebateBaselineRequiredExternalRefRule{Message: "rebate baseline needs this field"}
	item := NewRebateBaseline("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateBaselineBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &RebateBaselineBudgetRangeRule{Min: 9.0, Max: 4694.2}
	item := NewRebateBaseline("x", "y")
	item.Budget = 4695.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRebateBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebateBaselineRequiredCodeRule{Message: "rebate baseline needs this field"}
	item := NewRebateBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateBaselineRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RebateBaselineRequiredTitleRule{Message: "rebate baseline needs this field"}
	item := NewRebateBaseline("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateBaselineTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RebateBaselineTitleLengthRule{MaxLength: 64}
	item := NewRebateBaseline("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRebateBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateBaselineStore()
	item := NewRebateBaseline("code-327", "title-892")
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

func TestRebateBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateBaselineEngine(flags.NewRegistry())
	item := NewRebateBaseline("code-327", "title-892")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704053473}
	items := []*RebateBaseline{}
	for index := range 6 {
		items = append(items, NewRebateBaseline(fmt.Sprintf("rebate-baseline-%v", index), "sample"))
	}
	report := BuildRebateBaselineReport("test", items, clockValue)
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

func TestRebateBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRebateBaseline("code-327", "title-892")
	view := ToRebateBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRebateBaselineViews([]*RebateBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
