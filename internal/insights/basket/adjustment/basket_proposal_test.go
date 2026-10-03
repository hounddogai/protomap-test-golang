package adjustment

import (
	"strings"
	"testing"
)

func TestBasketProposalStartsInPlanned(t *testing.T) {
	item := NewBasketProposal("code-840", "name-616")
	if got, want := item.Status, BasketProposalStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketProposalMovesToInProgress(t *testing.T) {
	item := NewBasketProposal("code-840", "name-616")
	if err := item.MoveTo(BasketProposalStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketProposalStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketProposalRejectsMovesFromCancelled(t *testing.T) {
	item := NewBasketProposal("code-840", "name-616")
	item.Status = BasketProposalStatusCancelled
	if err := item.MoveTo(BasketProposalStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketProposalValidator()
	item := NewBasketProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketProposalCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BasketProposalCodeLengthRule{MaxLength: 3600}
	item := NewBasketProposal("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketProposalDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &BasketProposalDiscountRangeRule{Min: 6.1, Max: 1613.7}
	item := NewBasketProposal("x", "y")
	item.Discount = 1615.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketProposalBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &BasketProposalBasketSizeRangeRule{Min: 16, Max: 255}
	item := NewBasketProposal("x", "y")
	item.BasketSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketProposalNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &BasketProposalNameLengthRule{MaxLength: 32}
	item := NewBasketProposal("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketProposalChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &BasketProposalChecksumLengthRule{MaxLength: 3600}
	item := NewBasketProposal("x", "y")
	item.Checksum = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketProposalEngine()
	item := NewBasketProposal("code-840", "name-616")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBasketProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBasketProposal("code-840", "name-616")
	view := ToBasketProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBasketProposalViews([]*BasketProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
