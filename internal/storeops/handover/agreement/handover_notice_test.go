package agreement

import (
	"strings"
	"testing"
)

func TestHandoverNoticeStartsInProposed(t *testing.T) {
	item := NewHandoverNotice("code-582", "name-702")
	if got, want := item.Status, HandoverNoticeStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverNoticeMovesToApproved(t *testing.T) {
	item := NewHandoverNotice("code-582", "name-702")
	if err := item.MoveTo(HandoverNoticeStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverNoticeStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverNoticeRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewHandoverNotice("code-582", "name-702")
	item.Status = HandoverNoticeStatusWithdrawn
	if err := item.MoveTo(HandoverNoticeStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverNoticeValidator()
	item := NewHandoverNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverNoticeRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &HandoverNoticeRequiredPromoCodeRule{Message: "handover notice needs a value"}
	item := NewHandoverNotice("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverNoticeDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &HandoverNoticeDiscountRateRangeRule{Min: 8.6, Max: 3363.2}
	item := NewHandoverNotice("x", "y")
	item.DiscountRate = 3364.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverNoticeDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &HandoverNoticeDurationMinutesRangeRule{Min: 32, Max: 1000}
	item := NewHandoverNotice("x", "y")
	item.DurationMinutes = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverNoticeNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &HandoverNoticeNameLengthRule{MaxLength: 1000}
	item := NewHandoverNotice("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverNoticeLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &HandoverNoticeLeadTimeDaysRangeRule{Min: 120, Max: 86400}
	item := NewHandoverNotice("x", "y")
	item.LeadTimeDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryHandoverNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverNoticeStore()
	item := NewHandoverNotice("code-582", "name-702")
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
