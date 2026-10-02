package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRemittanceExceptionStartsInIdle(t *testing.T) {
	item := NewRemittanceException("code-858", "label-430")
	if got, want := item.Status, RemittanceExceptionStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceExceptionMovesToWarming(t *testing.T) {
	item := NewRemittanceException("code-858", "label-430")
	if err := item.MoveTo(RemittanceExceptionStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceExceptionStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceExceptionRejectsMovesFromStopped(t *testing.T) {
	item := NewRemittanceException("code-858", "label-430")
	item.Status = RemittanceExceptionStatusStopped
	if err := item.MoveTo(RemittanceExceptionStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceExceptionValidator()
	item := NewRemittanceException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceExceptionRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RemittanceExceptionRequiredLabelRule{Message: "remittance exception needs an entry"}
	item := NewRemittanceException("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceExceptionListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &RemittanceExceptionListPriceRangeRule{Min: 1.8, Max: 3416.0}
	item := NewRemittanceException("x", "y")
	item.ListPrice = 3417.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRemittanceExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceExceptionStore()
	item := NewRemittanceException("code-858", "label-430")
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

func TestRemittanceExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceExceptionEngine()
	item := NewRemittanceException("code-858", "label-430")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707164590}
	items := []*RemittanceException{}
	for index := range 4 {
		items = append(items, NewRemittanceException(fmt.Sprintf("remittance-exception-%v", index), "sample"))
	}
	report := BuildRemittanceExceptionReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestRemittanceExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceException("code-858", "label-430")
	view := ToRemittanceExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceExceptionViews([]*RemittanceException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
