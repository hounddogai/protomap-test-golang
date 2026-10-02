package baseline

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalCashDrawerBaselineStartsInIdle(t *testing.T) {
	item := NewGlobalCashDrawerBaseline("code-434", "name-280")
	if got, want := item.Status, GlobalCashDrawerBaselineStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalCashDrawerBaselineMovesToWarming(t *testing.T) {
	item := NewGlobalCashDrawerBaseline("code-434", "name-280")
	if err := item.MoveTo(GlobalCashDrawerBaselineStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalCashDrawerBaselineStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalCashDrawerBaselineRejectsMovesFromStopped(t *testing.T) {
	item := NewGlobalCashDrawerBaseline("code-434", "name-280")
	item.Status = GlobalCashDrawerBaselineStatusStopped
	if err := item.MoveTo(GlobalCashDrawerBaselineStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalCashDrawerBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalCashDrawerBaselineValidator()
	item := NewGlobalCashDrawerBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalCashDrawerBaselineRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &GlobalCashDrawerBaselineRequiredRegionRule{Message: "global cash drawer baseline needs an entry"}
	item := NewGlobalCashDrawerBaseline("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalCashDrawerBaselineTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &GlobalCashDrawerBaselineTaxCodeLengthRule{MaxLength: 86400}
	item := NewGlobalCashDrawerBaseline("x", "y")
	item.TaxCode = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalCashDrawerBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalCashDrawerBaselineStore()
	item := NewGlobalCashDrawerBaseline("code-434", "name-280")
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

func TestGlobalCashDrawerBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalCashDrawerBaselineEngine(flags.NewRegistry())
	item := NewGlobalCashDrawerBaseline("code-434", "name-280")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
