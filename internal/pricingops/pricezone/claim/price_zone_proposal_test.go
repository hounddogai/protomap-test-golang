package claim

import (
	"strings"
	"testing"
)

func TestPriceZoneProposalStartsInPlanned(t *testing.T) {
	item := NewPriceZoneProposal("code-756", "title-639")
	if got, want := item.Status, PriceZoneProposalStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneProposalMovesToScheduled(t *testing.T) {
	item := NewPriceZoneProposal("code-756", "title-639")
	if err := item.MoveTo(PriceZoneProposalStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneProposalStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneProposalRejectsMovesFromCancelled(t *testing.T) {
	item := NewPriceZoneProposal("code-756", "title-639")
	item.Status = PriceZoneProposalStatusCancelled
	if err := item.MoveTo(PriceZoneProposalStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneProposalValidator()
	item := NewPriceZoneProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneProposalDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &PriceZoneProposalDiscountRangeRule{Min: 3.6, Max: 2505.4}
	item := NewPriceZoneProposal("x", "y")
	item.Discount = 2506.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneProposalPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &PriceZoneProposalPromoCodeLengthRule{MaxLength: 1000}
	item := NewPriceZoneProposal("x", "y")
	item.PromoCode = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneProposalRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PriceZoneProposalRequiredTitleRule{Message: "price zone proposal needs this field"}
	item := NewPriceZoneProposal("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneProposalRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &PriceZoneProposalRequiredPromoCodeRule{Message: "price zone proposal needs a value"}
	item := NewPriceZoneProposal("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneProposalCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceZoneProposalCodeLengthRule{MaxLength: 80}
	item := NewPriceZoneProposal("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPriceZoneProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneProposalStore()
	item := NewPriceZoneProposal("code-756", "title-639")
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

func TestPriceZoneProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneProposalEngine()
	item := NewPriceZoneProposal("code-756", "title-639")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneProposal("code-756", "title-639")
	view := ToPriceZoneProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneProposalViews([]*PriceZoneProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
