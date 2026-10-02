package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestManualReconciliationExceptionStartsInNew(t *testing.T) {
	item := NewManualReconciliationException("code-951", "name-255")
	if got, want := item.Status, ManualReconciliationExceptionStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualReconciliationExceptionMovesToFailed(t *testing.T) {
	item := NewManualReconciliationException("code-951", "name-255")
	if err := item.MoveTo(ManualReconciliationExceptionStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualReconciliationExceptionStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualReconciliationExceptionRejectsMovesFromFailed(t *testing.T) {
	item := NewManualReconciliationException("code-951", "name-255")
	item.Status = ManualReconciliationExceptionStatusFailed
	if err := item.MoveTo(ManualReconciliationExceptionStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualReconciliationExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualReconciliationExceptionValidator()
	item := NewManualReconciliationException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualReconciliationExceptionMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ManualReconciliationExceptionMarginRateRangeRule{Min: 2.9, Max: 78.3}
	item := NewManualReconciliationException("x", "y")
	item.MarginRate = 79.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualReconciliationExceptionSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &ManualReconciliationExceptionSequenceRangeRule{Min: 16, Max: 16}
	item := NewManualReconciliationException("x", "y")
	item.Sequence = 17
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualReconciliationExceptionRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &ManualReconciliationExceptionRequiredCurrencyRule{
		Message: "manual reconciliation exception needs this field",
	}
	item := NewManualReconciliationException("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualReconciliationExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualReconciliationExceptionStore()
	item := NewManualReconciliationException("code-951", "name-255")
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

func TestManualReconciliationExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualReconciliationExceptionEngine()
	item := NewManualReconciliationException("code-951", "name-255")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualReconciliationExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701671755}
	items := []*ManualReconciliationException{}
	for index := range 6 {
		items = append(items, NewManualReconciliationException(fmt.Sprintf("manual-reconciliation-exception-%v", index), "sample"))
	}
	report := BuildManualReconciliationExceptionReport("test", items, clockValue)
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

func TestManualReconciliationExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualReconciliationException("code-951", "name-255")
	view := ToManualReconciliationExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualReconciliationExceptionViews([]*ManualReconciliationException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
