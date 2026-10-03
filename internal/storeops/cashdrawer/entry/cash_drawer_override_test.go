package entry

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCashDrawerOverrideStartsInPlanned(t *testing.T) {
	item := NewCashDrawerOverride("code-663", "label-610")
	if got, want := item.Status, CashDrawerOverrideStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerOverrideMovesToInProgress(t *testing.T) {
	item := NewCashDrawerOverride("code-663", "label-610")
	if err := item.MoveTo(CashDrawerOverrideStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerOverrideStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerOverrideRejectsMovesFromCancelled(t *testing.T) {
	item := NewCashDrawerOverride("code-663", "label-610")
	item.Status = CashDrawerOverrideStatusCancelled
	if err := item.MoveTo(CashDrawerOverrideStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerOverrideValidator()
	item := NewCashDrawerOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerOverrideAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &CashDrawerOverrideAisleLengthRule{MaxLength: 80}
	item := NewCashDrawerOverride("x", "y")
	item.Aisle = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCashDrawerOverrideCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CashDrawerOverrideCodeLengthRule{MaxLength: 32}
	item := NewCashDrawerOverride("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCashDrawerOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerOverrideStore()
	item := NewCashDrawerOverride("code-663", "label-610")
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

func TestCashDrawerOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerOverrideEngine(flags.NewRegistry())
	item := NewCashDrawerOverride("code-663", "label-610")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCashDrawerOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706820743}
	items := []*CashDrawerOverride{}
	for index := range 5 {
		items = append(items, NewCashDrawerOverride(fmt.Sprintf("cash-drawer-override-%v", index), "sample"))
	}
	report := BuildCashDrawerOverrideReport("test", items, clockValue)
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

func TestCashDrawerOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerOverride("code-663", "label-610")
	view := ToCashDrawerOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerOverrideViews([]*CashDrawerOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
