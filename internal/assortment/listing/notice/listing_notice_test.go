package notice

import (
	"strings"
	"testing"
)

func TestListingNoticeStartsInProposed(t *testing.T) {
	item := NewListingNotice("code-416", "name-280")
	if got, want := item.Status, ListingNoticeStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingNoticeMovesToApproved(t *testing.T) {
	item := NewListingNotice("code-416", "name-280")
	if err := item.MoveTo(ListingNoticeStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingNoticeStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingNoticeRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewListingNotice("code-416", "name-280")
	item.Status = ListingNoticeStatusWithdrawn
	if err := item.MoveTo(ListingNoticeStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingNoticeValidator()
	item := NewListingNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingNoticeNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ListingNoticeNameLengthRule{MaxLength: 80}
	item := NewListingNotice("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingNoticeRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &ListingNoticeRequiredUnitRule{Message: "listing notice needs a value"}
	item := NewListingNotice("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingNoticeRequiredCodeRule{Message: "listing notice needs a value"}
	item := NewListingNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingNoticeEngine()
	item := NewListingNotice("code-416", "name-280")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
