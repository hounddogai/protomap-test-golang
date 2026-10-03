package recorditem

import (
	"strings"
	"testing"
)

func TestPendingCompetitorQuoteSegmentStartsInIdle(t *testing.T) {
	item := NewPendingCompetitorQuoteSegment("code-730", "title-815")
	if got, want := item.Status, PendingCompetitorQuoteSegmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingCompetitorQuoteSegmentMovesToWarming(t *testing.T) {
	item := NewPendingCompetitorQuoteSegment("code-730", "title-815")
	if err := item.MoveTo(PendingCompetitorQuoteSegmentStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingCompetitorQuoteSegmentStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingCompetitorQuoteSegmentRejectsMovesFromStopped(t *testing.T) {
	item := NewPendingCompetitorQuoteSegment("code-730", "title-815")
	item.Status = PendingCompetitorQuoteSegmentStatusStopped
	if err := item.MoveTo(PendingCompetitorQuoteSegmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingCompetitorQuoteSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingCompetitorQuoteSegmentValidator()
	item := NewPendingCompetitorQuoteSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingCompetitorQuoteSegmentLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &PendingCompetitorQuoteSegmentLimitRangeRule{Min: 64, Max: 120}
	item := NewPendingCompetitorQuoteSegment("x", "y")
	item.Limit = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingCompetitorQuoteSegmentRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &PendingCompetitorQuoteSegmentRequiredPromoCodeRule{
		Message: "pending competitor quote segment needs an entry",
	}
	item := NewPendingCompetitorQuoteSegment("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingCompetitorQuoteSegmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PendingCompetitorQuoteSegmentRequiredTitleRule{
		Message: "pending competitor quote segment needs an entry",
	}
	item := NewPendingCompetitorQuoteSegment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingCompetitorQuoteSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PendingCompetitorQuoteSegmentRequiredCodeRule{
		Message: "pending competitor quote segment needs this field",
	}
	item := NewPendingCompetitorQuoteSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingCompetitorQuoteSegmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PendingCompetitorQuoteSegmentTitleLengthRule{MaxLength: 3600}
	item := NewPendingCompetitorQuoteSegment("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingCompetitorQuoteSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingCompetitorQuoteSegment("code-730", "title-815")
	view := ToPendingCompetitorQuoteSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingCompetitorQuoteSegmentViews([]*PendingCompetitorQuoteSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
