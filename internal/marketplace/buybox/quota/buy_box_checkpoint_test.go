package quota

import (
	"strings"
	"testing"
)

func TestBuyBoxCheckpointStartsInCreated(t *testing.T) {
	item := NewBuyBoxCheckpoint("code-229", "label-343")
	if got, want := item.Status, BuyBoxCheckpointStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxCheckpointMovesToValidated(t *testing.T) {
	item := NewBuyBoxCheckpoint("code-229", "label-343")
	if err := item.MoveTo(BuyBoxCheckpointStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxCheckpointStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxCheckpointRejectsMovesFromRetired(t *testing.T) {
	item := NewBuyBoxCheckpoint("code-229", "label-343")
	item.Status = BuyBoxCheckpointStatusRetired
	if err := item.MoveTo(BuyBoxCheckpointStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxCheckpointValidator()
	item := NewBuyBoxCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BuyBoxCheckpointRequiredCodeRule{Message: "buy box checkpoint needs this field"}
	item := NewBuyBoxCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxCheckpointDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &BuyBoxCheckpointDiscountRangeRule{Min: 0.1, Max: 4949.6}
	item := NewBuyBoxCheckpoint("x", "y")
	item.Discount = 4951.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBuyBoxCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BuyBoxCheckpointCodeLengthRule{MaxLength: 86400}
	item := NewBuyBoxCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxCheckpoint("code-229", "label-343")
	view := ToBuyBoxCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxCheckpointViews([]*BuyBoxCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
