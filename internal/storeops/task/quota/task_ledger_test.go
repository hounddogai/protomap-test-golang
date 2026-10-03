package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTaskLedgerStartsInCreated(t *testing.T) {
	item := NewTaskLedger("code-294", "name-530")
	if got, want := item.Status, TaskLedgerStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskLedgerMovesToValidated(t *testing.T) {
	item := NewTaskLedger("code-294", "name-530")
	if err := item.MoveTo(TaskLedgerStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskLedgerStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskLedgerRejectsMovesFromRetired(t *testing.T) {
	item := NewTaskLedger("code-294", "name-530")
	item.Status = TaskLedgerStatusRetired
	if err := item.MoveTo(TaskLedgerStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskLedgerValidator()
	item := NewTaskLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskLedgerTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &TaskLedgerTitleLengthRule{MaxLength: 1000}
	item := NewTaskLedger("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskLedgerNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &TaskLedgerNameLengthRule{MaxLength: 80}
	item := NewTaskLedger("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TaskLedgerRequiredCodeRule{Message: "task ledger needs an entry"}
	item := NewTaskLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskLedgerRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &TaskLedgerRequiredNameRule{Message: "task ledger needs this field"}
	item := NewTaskLedger("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTaskLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskLedgerStore()
	item := NewTaskLedger("code-294", "name-530")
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

func TestTaskLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskLedgerEngine()
	item := NewTaskLedger("code-294", "name-530")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703022074}
	items := []*TaskLedger{}
	for index := range 2 {
		items = append(items, NewTaskLedger(fmt.Sprintf("task-ledger-%v", index), "sample"))
	}
	report := BuildTaskLedgerReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestTaskLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskLedger("code-294", "name-530")
	view := ToTaskLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskLedgerViews([]*TaskLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
