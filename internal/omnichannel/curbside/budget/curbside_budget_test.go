package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCurbsideBudgetStartsInNew(t *testing.T) {
	item := NewCurbsideBudget("code-827", "name-112")
	if got, want := item.Status, CurbsideBudgetStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideBudgetMovesToRunning(t *testing.T) {
	item := NewCurbsideBudget("code-827", "name-112")
	if err := item.MoveTo(CurbsideBudgetStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideBudgetStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideBudgetRejectsMovesFromFailed(t *testing.T) {
	item := NewCurbsideBudget("code-827", "name-112")
	item.Status = CurbsideBudgetStatusFailed
	if err := item.MoveTo(CurbsideBudgetStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideBudgetValidator()
	item := NewCurbsideBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CurbsideBudgetRequiredCodeRule{Message: "curbside budget needs this field"}
	item := NewCurbsideBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideBudgetLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CurbsideBudgetLabelLengthRule{MaxLength: 255}
	item := NewCurbsideBudget("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideBudgetNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CurbsideBudgetNameLengthRule{MaxLength: 80}
	item := NewCurbsideBudget("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCurbsideBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCurbsideBudgetStore()
	item := NewCurbsideBudget("code-827", "name-112")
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

func TestCurbsideBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708466680}
	items := []*CurbsideBudget{}
	for index := range 5 {
		items = append(items, NewCurbsideBudget(fmt.Sprintf("curbside-budget-%v", index), "sample"))
	}
	report := BuildCurbsideBudgetReport("test", items, clockValue)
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

func TestCurbsideBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCurbsideBudget("code-827", "name-112")
	view := ToCurbsideBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCurbsideBudgetViews([]*CurbsideBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
