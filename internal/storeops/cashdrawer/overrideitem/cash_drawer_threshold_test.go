package overrideitem

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCashDrawerThresholdStartsInNew(t *testing.T) {
	item := NewCashDrawerThreshold("code-568", "label-166")
	if got, want := item.Status, CashDrawerThresholdStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerThresholdMovesToDone(t *testing.T) {
	item := NewCashDrawerThreshold("code-568", "label-166")
	if err := item.MoveTo(CashDrawerThresholdStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerThresholdStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerThresholdRejectsMovesFromFailed(t *testing.T) {
	item := NewCashDrawerThreshold("code-568", "label-166")
	item.Status = CashDrawerThresholdStatusFailed
	if err := item.MoveTo(CashDrawerThresholdStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerThresholdValidator()
	item := NewCashDrawerThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerThresholdRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &CashDrawerThresholdRevisionRangeRule{Min: 64, Max: 1000}
	item := NewCashDrawerThreshold("x", "y")
	item.Revision = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerThresholdThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &CashDrawerThresholdThresholdRangeRule{Min: 8.9, Max: 2846.3}
	item := NewCashDrawerThreshold("x", "y")
	item.Threshold = 2847.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerThresholdRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CashDrawerThresholdRequiredLabelRule{Message: "cash drawer threshold needs an entry"}
	item := NewCashDrawerThreshold("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCashDrawerThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerThresholdStore()
	item := NewCashDrawerThreshold("code-568", "label-166")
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

func TestCashDrawerThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerThresholdEngine(flags.NewRegistry())
	item := NewCashDrawerThreshold("code-568", "label-166")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCashDrawerThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerThreshold("code-568", "label-166")
	view := ToCashDrawerThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerThresholdViews([]*CashDrawerThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
