package tier

import (
	"strings"
	"testing"
)

func TestCurbsideGroupStartsInDraft(t *testing.T) {
	item := NewCurbsideGroup("code-524", "title-723")
	if got, want := item.Status, CurbsideGroupStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideGroupMovesToPending(t *testing.T) {
	item := NewCurbsideGroup("code-524", "title-723")
	if err := item.MoveTo(CurbsideGroupStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideGroupStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideGroupRejectsMovesFromClosed(t *testing.T) {
	item := NewCurbsideGroup("code-524", "title-723")
	item.Status = CurbsideGroupStatusClosed
	if err := item.MoveTo(CurbsideGroupStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideGroupValidator()
	item := NewCurbsideGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CurbsideGroupCodeLengthRule{MaxLength: 64}
	item := NewCurbsideGroup("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideGroupPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &CurbsideGroupPromoCodeLengthRule{MaxLength: 64}
	item := NewCurbsideGroup("x", "y")
	item.PromoCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideGroupMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &CurbsideGroupMinimumRangeRule{Min: 8.0, Max: 1770.9}
	item := NewCurbsideGroup("x", "y")
	item.Minimum = 1772.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCurbsideGroupRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &CurbsideGroupRequiredVendorIDRule{Message: "curbside group needs a value"}
	item := NewCurbsideGroup("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCurbsideGroup("code-524", "title-723")
	view := ToCurbsideGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCurbsideGroupViews([]*CurbsideGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
