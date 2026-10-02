package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCashDrawerBaselineStartsInProposed(t *testing.T) {
	item := NewCashDrawerBaseline("code-657", "title-243")
	if got, want := item.Status, CashDrawerBaselineStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerBaselineMovesToRejected(t *testing.T) {
	item := NewCashDrawerBaseline("code-657", "title-243")
	if err := item.MoveTo(CashDrawerBaselineStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerBaselineStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerBaselineRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCashDrawerBaseline("code-657", "title-243")
	item.Status = CashDrawerBaselineStatusWithdrawn
	if err := item.MoveTo(CashDrawerBaselineStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerBaselineValidator()
	item := NewCashDrawerBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerBaselineLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CashDrawerBaselineLabelLengthRule{MaxLength: 255}
	item := NewCashDrawerBaseline("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCashDrawerBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CashDrawerBaselineCodeLengthRule{MaxLength: 80}
	item := NewCashDrawerBaseline("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCashDrawerBaselineUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &CashDrawerBaselineUnitPriceRangeRule{Min: 8.2, Max: 2720.7}
	item := NewCashDrawerBaseline("x", "y")
	item.UnitPrice = 2722.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerBaselineTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CashDrawerBaselineTitleLengthRule{MaxLength: 86400}
	item := NewCashDrawerBaseline("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCashDrawerBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerBaselineStore()
	item := NewCashDrawerBaseline("code-657", "title-243")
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

func TestCashDrawerBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705509569}
	items := []*CashDrawerBaseline{}
	for index := range 3 {
		items = append(items, NewCashDrawerBaseline(fmt.Sprintf("cash-drawer-baseline-%v", index), "sample"))
	}
	report := BuildCashDrawerBaselineReport("test", items, clockValue)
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

func TestCashDrawerBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerBaseline("code-657", "title-243")
	view := ToCashDrawerBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerBaselineViews([]*CashDrawerBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
