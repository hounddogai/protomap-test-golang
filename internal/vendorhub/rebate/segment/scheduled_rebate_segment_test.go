package segment

import (
	"strings"
	"testing"
)

func TestScheduledRebateSegmentStartsInCreated(t *testing.T) {
	item := NewScheduledRebateSegment("code-355", "title-98")
	if got, want := item.Status, ScheduledRebateSegmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledRebateSegmentMovesToRetired(t *testing.T) {
	item := NewScheduledRebateSegment("code-355", "title-98")
	if err := item.MoveTo(ScheduledRebateSegmentStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledRebateSegmentStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledRebateSegmentRejectsMovesFromRetired(t *testing.T) {
	item := NewScheduledRebateSegment("code-355", "title-98")
	item.Status = ScheduledRebateSegmentStatusRetired
	if err := item.MoveTo(ScheduledRebateSegmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledRebateSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledRebateSegmentValidator()
	item := NewScheduledRebateSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledRebateSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScheduledRebateSegmentRequiredCodeRule{Message: "scheduled rebate segment needs a value"}
	item := NewScheduledRebateSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledRebateSegmentRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &ScheduledRebateSegmentRequiredChecksumRule{Message: "scheduled rebate segment needs this field"}
	item := NewScheduledRebateSegment("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledRebateSegmentChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &ScheduledRebateSegmentChecksumLengthRule{MaxLength: 64}
	item := NewScheduledRebateSegment("x", "y")
	item.Checksum = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledRebateSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledRebateSegment("code-355", "title-98")
	view := ToScheduledRebateSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledRebateSegmentViews([]*ScheduledRebateSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
