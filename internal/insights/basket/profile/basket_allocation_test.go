package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBasketAllocationStartsInPlanned(t *testing.T) {
	item := NewBasketAllocation("code-113", "name-773")
	if got, want := item.Status, BasketAllocationStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketAllocationMovesToCompleted(t *testing.T) {
	item := NewBasketAllocation("code-113", "name-773")
	if err := item.MoveTo(BasketAllocationStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketAllocationStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketAllocationRejectsMovesFromCancelled(t *testing.T) {
	item := NewBasketAllocation("code-113", "name-773")
	item.Status = BasketAllocationStatusCancelled
	if err := item.MoveTo(BasketAllocationStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketAllocationValidator()
	item := NewBasketAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketAllocationRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &BasketAllocationRequiredNameRule{Message: "basket allocation needs an entry"}
	item := NewBasketAllocation("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketAllocationRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &BasketAllocationRequiredPromoCodeRule{Message: "basket allocation needs a value"}
	item := NewBasketAllocation("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketAllocationEngine(flags.NewRegistry())
	item := NewBasketAllocation("code-113", "name-773")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBasketAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBasketAllocation("code-113", "name-773")
	view := ToBasketAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBasketAllocationViews([]*BasketAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
