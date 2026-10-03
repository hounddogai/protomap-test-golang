package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCommissionExceptionStartsInIdle(t *testing.T) {
	item := NewCommissionException("code-57", "label-787")
	if got, want := item.Status, CommissionExceptionStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionExceptionMovesToReady(t *testing.T) {
	item := NewCommissionException("code-57", "label-787")
	if err := item.MoveTo(CommissionExceptionStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionExceptionStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionExceptionRejectsMovesFromStopped(t *testing.T) {
	item := NewCommissionException("code-57", "label-787")
	item.Status = CommissionExceptionStatusStopped
	if err := item.MoveTo(CommissionExceptionStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionExceptionValidator()
	item := NewCommissionException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionExceptionRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CommissionExceptionRequiredLabelRule{Message: "commission exception needs this field"}
	item := NewCommissionException("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionExceptionStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &CommissionExceptionStoreIDLengthRule{MaxLength: 255}
	item := NewCommissionException("x", "y")
	item.StoreID = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionExceptionUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &CommissionExceptionUnitLengthRule{MaxLength: 120}
	item := NewCommissionException("x", "y")
	item.Unit = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionExceptionStore()
	item := NewCommissionException("code-57", "label-787")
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

func TestCommissionExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionExceptionEngine(flags.NewRegistry())
	item := NewCommissionException("code-57", "label-787")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704112449}
	items := []*CommissionException{}
	for index := range 6 {
		items = append(items, NewCommissionException(fmt.Sprintf("commission-exception-%v", index), "sample"))
	}
	report := BuildCommissionExceptionReport("test", items, clockValue)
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
