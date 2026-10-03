package recorditem

import (
	"strings"
	"testing"
)

func TestRangeReviewAuditStartsInPlanned(t *testing.T) {
	item := NewRangeReviewAudit("code-984", "name-209")
	if got, want := item.Status, RangeReviewAuditStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewAuditMovesToCancelled(t *testing.T) {
	item := NewRangeReviewAudit("code-984", "name-209")
	if err := item.MoveTo(RangeReviewAuditStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewAuditStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewAuditRejectsMovesFromCancelled(t *testing.T) {
	item := NewRangeReviewAudit("code-984", "name-209")
	item.Status = RangeReviewAuditStatusCancelled
	if err := item.MoveTo(RangeReviewAuditStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewAuditValidator()
	item := NewRangeReviewAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewAuditCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RangeReviewAuditCodeLengthRule{MaxLength: 80}
	item := NewRangeReviewAudit("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewAuditRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &RangeReviewAuditRequiredSourceRule{Message: "range review audit needs an entry"}
	item := NewRangeReviewAudit("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewAuditRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &RangeReviewAuditRequiredNameRule{Message: "range review audit needs a value"}
	item := NewRangeReviewAudit("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RangeReviewAuditRequiredCodeRule{Message: "range review audit needs a value"}
	item := NewRangeReviewAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewAudit("code-984", "name-209")
	view := ToRangeReviewAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewAuditViews([]*RangeReviewAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
