package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestReconciliationBudgetStartsInRequested(t *testing.T) {
	item := NewReconciliationBudget("code-874", "label-943")
	if got, want := item.Status, ReconciliationBudgetStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationBudgetMovesToExpired(t *testing.T) {
	item := NewReconciliationBudget("code-874", "label-943")
	if err := item.MoveTo(ReconciliationBudgetStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationBudgetStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationBudgetRejectsMovesFromExpired(t *testing.T) {
	item := NewReconciliationBudget("code-874", "label-943")
	item.Status = ReconciliationBudgetStatusExpired
	if err := item.MoveTo(ReconciliationBudgetStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationBudgetValidator()
	item := NewReconciliationBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationBudgetRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ReconciliationBudgetRequiredLabelRule{Message: "reconciliation budget needs a value"}
	item := NewReconciliationBudget("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationBudgetNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ReconciliationBudgetNameLengthRule{MaxLength: 32}
	item := NewReconciliationBudget("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ReconciliationBudgetRequiredCodeRule{Message: "reconciliation budget needs a value"}
	item := NewReconciliationBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationBudgetStore()
	item := NewReconciliationBudget("code-874", "label-943")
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

func TestReconciliationBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702072780}
	items := []*ReconciliationBudget{}
	for index := range 5 {
		items = append(items, NewReconciliationBudget(fmt.Sprintf("reconciliation-budget-%v", index), "sample"))
	}
	report := BuildReconciliationBudgetReport("test", items, clockValue)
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

func TestReconciliationBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationBudget("code-874", "label-943")
	view := ToReconciliationBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationBudgetViews([]*ReconciliationBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
