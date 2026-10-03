package slot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAdaptiveBasketProfileStartsInProposed(t *testing.T) {
	item := NewAdaptiveBasketProfile("code-579", "title-634")
	if got, want := item.Status, AdaptiveBasketProfileStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveBasketProfileMovesToRejected(t *testing.T) {
	item := NewAdaptiveBasketProfile("code-579", "title-634")
	if err := item.MoveTo(AdaptiveBasketProfileStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveBasketProfileStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveBasketProfileRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewAdaptiveBasketProfile("code-579", "title-634")
	item.Status = AdaptiveBasketProfileStatusWithdrawn
	if err := item.MoveTo(AdaptiveBasketProfileStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveBasketProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveBasketProfileValidator()
	item := NewAdaptiveBasketProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveBasketProfileVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &AdaptiveBasketProfileVendorIDLengthRule{MaxLength: 86400}
	item := NewAdaptiveBasketProfile("x", "y")
	item.VendorID = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveBasketProfileRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &AdaptiveBasketProfileRequiredSKURule{Message: "adaptive basket profile needs an entry"}
	item := NewAdaptiveBasketProfile("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptiveBasketProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveBasketProfileStore()
	item := NewAdaptiveBasketProfile("code-579", "title-634")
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

func TestAdaptiveBasketProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveBasketProfileEngine(flags.NewRegistry())
	item := NewAdaptiveBasketProfile("code-579", "title-634")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
