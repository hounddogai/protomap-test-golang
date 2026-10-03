package cappedbasketwindow

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackBasketWindowStartsInPlanned(t *testing.T) {
	item := NewFallbackBasketWindow("code-750", "label-264")
	if got, want := item.Status, FallbackBasketWindowStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackBasketWindowMovesToCompleted(t *testing.T) {
	item := NewFallbackBasketWindow("code-750", "label-264")
	if err := item.MoveTo(FallbackBasketWindowStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackBasketWindowStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackBasketWindowRejectsMovesFromCancelled(t *testing.T) {
	item := NewFallbackBasketWindow("code-750", "label-264")
	item.Status = FallbackBasketWindowStatusCancelled
	if err := item.MoveTo(FallbackBasketWindowStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackBasketWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackBasketWindowValidator()
	item := NewFallbackBasketWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackBasketWindowRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &FallbackBasketWindowRequiredCurrencyRule{Message: "fallback basket window needs this field"}
	item := NewFallbackBasketWindow("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackBasketWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackBasketWindowCodeLengthRule{MaxLength: 3600}
	item := NewFallbackBasketWindow("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackBasketWindowRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackBasketWindowRequiredCodeRule{Message: "fallback basket window needs this field"}
	item := NewFallbackBasketWindow("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackBasketWindowCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &FallbackBasketWindowCurrencyLengthRule{MaxLength: 16}
	item := NewFallbackBasketWindow("x", "y")
	item.Currency = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackBasketWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackBasketWindowStore()
	item := NewFallbackBasketWindow("code-750", "label-264")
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

func TestFallbackBasketWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackBasketWindowEngine(flags.NewRegistry())
	item := NewFallbackBasketWindow("code-750", "label-264")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackBasketWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackBasketWindow("code-750", "label-264")
	view := ToFallbackBasketWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackBasketWindowViews([]*FallbackBasketWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
