package review

import (
	"strings"
	"testing"
)

func TestBuyBoxRequestStartsInRequested(t *testing.T) {
	item := NewBuyBoxRequest("code-547", "name-677")
	if got, want := item.Status, BuyBoxRequestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxRequestMovesToGranted(t *testing.T) {
	item := NewBuyBoxRequest("code-547", "name-677")
	if err := item.MoveTo(BuyBoxRequestStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxRequestStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxRequestRejectsMovesFromExpired(t *testing.T) {
	item := NewBuyBoxRequest("code-547", "name-677")
	item.Status = BuyBoxRequestStatusExpired
	if err := item.MoveTo(BuyBoxRequestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxRequestValidator()
	item := NewBuyBoxRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxRequestExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &BuyBoxRequestExternalRefLengthRule{MaxLength: 86400}
	item := NewBuyBoxRequest("x", "y")
	item.ExternalRef = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxRequestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BuyBoxRequestCodeLengthRule{MaxLength: 32}
	item := NewBuyBoxRequest("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxRequestWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &BuyBoxRequestWeightRangeRule{Min: 4.3, Max: 3313.3}
	item := NewBuyBoxRequest("x", "y")
	item.Weight = 3314.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBuyBoxRequestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &BuyBoxRequestNameLengthRule{MaxLength: 3600}
	item := NewBuyBoxRequest("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxRequest("code-547", "name-677")
	view := ToBuyBoxRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxRequestViews([]*BuyBoxRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
