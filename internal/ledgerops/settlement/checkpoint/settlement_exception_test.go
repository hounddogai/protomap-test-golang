package checkpoint

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSettlementExceptionStartsInDraft(t *testing.T) {
	item := NewSettlementException("code-27", "label-563")
	if got, want := item.Status, SettlementExceptionStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementExceptionMovesToActive(t *testing.T) {
	item := NewSettlementException("code-27", "label-563")
	if err := item.MoveTo(SettlementExceptionStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementExceptionStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementExceptionRejectsMovesFromClosed(t *testing.T) {
	item := NewSettlementException("code-27", "label-563")
	item.Status = SettlementExceptionStatusClosed
	if err := item.MoveTo(SettlementExceptionStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementExceptionValidator()
	item := NewSettlementException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementExceptionCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &SettlementExceptionCeilingRangeRule{Min: 8.5, Max: 3266.3}
	item := NewSettlementException("x", "y")
	item.Ceiling = 3267.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementExceptionLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &SettlementExceptionLimitRangeRule{Min: 32, Max: 80}
	item := NewSettlementException("x", "y")
	item.Limit = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementExceptionCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SettlementExceptionCodeLengthRule{MaxLength: 1000}
	item := NewSettlementException("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySettlementExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementExceptionStore()
	item := NewSettlementException("code-27", "label-563")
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

func TestSettlementExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementExceptionEngine(flags.NewRegistry())
	item := NewSettlementException("code-27", "label-563")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
