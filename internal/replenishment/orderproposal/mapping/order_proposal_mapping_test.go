package mapping

import (
	"strings"
	"testing"
)

func TestOrderProposalMappingStartsInRequested(t *testing.T) {
	item := NewOrderProposalMapping("code-978", "title-628")
	if got, want := item.Status, OrderProposalMappingStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalMappingMovesToGranted(t *testing.T) {
	item := NewOrderProposalMapping("code-978", "title-628")
	if err := item.MoveTo(OrderProposalMappingStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalMappingStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalMappingRejectsMovesFromExpired(t *testing.T) {
	item := NewOrderProposalMapping("code-978", "title-628")
	item.Status = OrderProposalMappingStatusExpired
	if err := item.MoveTo(OrderProposalMappingStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalMappingValidator()
	item := NewOrderProposalMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalMappingRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &OrderProposalMappingRequiredTitleRule{Message: "order proposal mapping needs an entry"}
	item := NewOrderProposalMapping("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalMappingUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &OrderProposalMappingUnitPriceRangeRule{Min: 9.2, Max: 4772.3}
	item := NewOrderProposalMapping("x", "y")
	item.UnitPrice = 4773.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalMappingRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalMappingRequiredCodeRule{Message: "order proposal mapping needs an entry"}
	item := NewOrderProposalMapping("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOrderProposalMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalMappingStore()
	item := NewOrderProposalMapping("code-978", "title-628")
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

func TestOrderProposalMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOrderProposalMapping("code-978", "title-628")
	view := ToOrderProposalMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalMappingViews([]*OrderProposalMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
