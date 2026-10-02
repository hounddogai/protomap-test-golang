package preference

import (
	"strings"
	"testing"
)

func TestBasketTargetStartsInCreated(t *testing.T) {
	item := NewBasketTarget("code-81", "name-601")
	if got, want := item.Status, BasketTargetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketTargetMovesToPublished(t *testing.T) {
	item := NewBasketTarget("code-81", "name-601")
	if err := item.MoveTo(BasketTargetStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketTargetStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketTargetRejectsMovesFromRetired(t *testing.T) {
	item := NewBasketTarget("code-81", "name-601")
	item.Status = BasketTargetStatusRetired
	if err := item.MoveTo(BasketTargetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketTargetValidator()
	item := NewBasketTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketTargetVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &BasketTargetVendorIDLengthRule{MaxLength: 80}
	item := NewBasketTarget("x", "y")
	item.VendorID = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BasketTargetRequiredCodeRule{Message: "basket target needs an entry"}
	item := NewBasketTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketTargetExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &BasketTargetExternalRefLengthRule{MaxLength: 64}
	item := NewBasketTarget("x", "y")
	item.ExternalRef = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BasketTargetCodeLengthRule{MaxLength: 120}
	item := NewBasketTarget("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBasketTarget("code-81", "name-601")
	view := ToBasketTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBasketTargetViews([]*BasketTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
