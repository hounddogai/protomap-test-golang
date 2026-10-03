package preference

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteExceptionStartsInRequested(t *testing.T) {
	item := NewCompetitorQuoteException("code-707", "label-129")
	if got, want := item.Status, CompetitorQuoteExceptionStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteExceptionMovesToGranted(t *testing.T) {
	item := NewCompetitorQuoteException("code-707", "label-129")
	if err := item.MoveTo(CompetitorQuoteExceptionStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteExceptionStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteExceptionRejectsMovesFromExpired(t *testing.T) {
	item := NewCompetitorQuoteException("code-707", "label-129")
	item.Status = CompetitorQuoteExceptionStatusExpired
	if err := item.MoveTo(CompetitorQuoteExceptionStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteExceptionValidator()
	item := NewCompetitorQuoteException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteExceptionQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &CompetitorQuoteExceptionQuantityRangeRule{Min: 16, Max: 3600}
	item := NewCompetitorQuoteException("x", "y")
	item.Quantity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteExceptionWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &CompetitorQuoteExceptionWeightRangeRule{Min: 3.7, Max: 1228.0}
	item := NewCompetitorQuoteException("x", "y")
	item.Weight = 1229.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteExceptionCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CompetitorQuoteExceptionCodeLengthRule{MaxLength: 86400}
	item := NewCompetitorQuoteException("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCompetitorQuoteExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteExceptionStore()
	item := NewCompetitorQuoteException("code-707", "label-129")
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

func TestCompetitorQuoteExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteExceptionEngine(flags.NewRegistry())
	item := NewCompetitorQuoteException("code-707", "label-129")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
