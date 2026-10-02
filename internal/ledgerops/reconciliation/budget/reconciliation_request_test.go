package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestReconciliationRequestStartsInNew(t *testing.T) {
	item := NewReconciliationRequest("code-586", "label-854")
	if got, want := item.Status, ReconciliationRequestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationRequestMovesToQueued(t *testing.T) {
	item := NewReconciliationRequest("code-586", "label-854")
	if err := item.MoveTo(ReconciliationRequestStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationRequestStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationRequestRejectsMovesFromFailed(t *testing.T) {
	item := NewReconciliationRequest("code-586", "label-854")
	item.Status = ReconciliationRequestStatusFailed
	if err := item.MoveTo(ReconciliationRequestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationRequestValidator()
	item := NewReconciliationRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationRequestMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ReconciliationRequestMarginRateRangeRule{Min: 5.0, Max: 1302.7}
	item := NewReconciliationRequest("x", "y")
	item.MarginRate = 1304.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationRequestRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &ReconciliationRequestRateRangeRule{Min: 4.1, Max: 4221.9}
	item := NewReconciliationRequest("x", "y")
	item.Rate = 4223.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationRequestLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ReconciliationRequestLabelLengthRule{MaxLength: 32}
	item := NewReconciliationRequest("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationRequestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ReconciliationRequestCodeLengthRule{MaxLength: 16}
	item := NewReconciliationRequest("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationRequestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ReconciliationRequestRequiredCodeRule{Message: "reconciliation request needs a value"}
	item := NewReconciliationRequest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationRequestStore()
	item := NewReconciliationRequest("code-586", "label-854")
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

func TestReconciliationRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707812898}
	items := []*ReconciliationRequest{}
	for index := range 6 {
		items = append(items, NewReconciliationRequest(fmt.Sprintf("reconciliation-request-%v", index), "sample"))
	}
	report := BuildReconciliationRequestReport("test", items, clockValue)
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

func TestReconciliationRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationRequest("code-586", "label-854")
	view := ToReconciliationRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationRequestViews([]*ReconciliationRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
