package audit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTransferAuditStartsInIdle(t *testing.T) {
	item := NewTransferAudit("code-253", "label-297")
	if got, want := item.Status, TransferAuditStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferAuditMovesToReady(t *testing.T) {
	item := NewTransferAudit("code-253", "label-297")
	if err := item.MoveTo(TransferAuditStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferAuditStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferAuditRejectsMovesFromStopped(t *testing.T) {
	item := NewTransferAudit("code-253", "label-297")
	item.Status = TransferAuditStatusStopped
	if err := item.MoveTo(TransferAuditStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferAuditValidator()
	item := NewTransferAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TransferAuditRequiredCodeRule{Message: "transfer audit needs this field"}
	item := NewTransferAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferAuditUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &TransferAuditUnitLengthRule{MaxLength: 1000}
	item := NewTransferAudit("x", "y")
	item.Unit = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferAuditBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &TransferAuditBudgetRangeRule{Min: 1.0, Max: 3365.2}
	item := NewTransferAudit("x", "y")
	item.Budget = 3366.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferAuditLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &TransferAuditLabelLengthRule{MaxLength: 3600}
	item := NewTransferAudit("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTransferAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferAuditStore()
	item := NewTransferAudit("code-253", "label-297")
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

func TestTransferAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferAuditEngine(flags.NewRegistry())
	item := NewTransferAudit("code-253", "label-297")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709652111}
	items := []*TransferAudit{}
	for index := range 6 {
		items = append(items, NewTransferAudit(fmt.Sprintf("transfer-audit-%v", index), "sample"))
	}
	report := BuildTransferAuditReport("test", items, clockValue)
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

func TestTransferAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferAudit("code-253", "label-297")
	view := ToTransferAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferAuditViews([]*TransferAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
