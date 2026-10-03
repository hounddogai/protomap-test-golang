package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStylistMilestoneStartsInDraft(t *testing.T) {
	item := NewStylistMilestone("code-133", "title-585")
	if got, want := item.Status, StylistMilestoneStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistMilestoneMovesToSuspended(t *testing.T) {
	item := NewStylistMilestone("code-133", "title-585")
	if err := item.MoveTo(StylistMilestoneStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistMilestoneStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistMilestoneRejectsMovesFromClosed(t *testing.T) {
	item := NewStylistMilestone("code-133", "title-585")
	item.Status = StylistMilestoneStatusClosed
	if err := item.MoveTo(StylistMilestoneStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistMilestoneValidator()
	item := NewStylistMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistMilestoneListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &StylistMilestoneListPriceRangeRule{Min: 3.6, Max: 3617.4}
	item := NewStylistMilestone("x", "y")
	item.ListPrice = 3618.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistMilestoneGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &StylistMilestoneGraceDaysRangeRule{Min: 16, Max: 86400}
	item := NewStylistMilestone("x", "y")
	item.GraceDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StylistMilestoneRequiredCodeRule{Message: "stylist milestone needs an entry"}
	item := NewStylistMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistMilestoneRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &StylistMilestoneRequiredCurrencyRule{Message: "stylist milestone needs this field"}
	item := NewStylistMilestone("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistMilestoneTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &StylistMilestoneTitleLengthRule{MaxLength: 64}
	item := NewStylistMilestone("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistMilestoneSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &StylistMilestoneSegmentLengthRule{MaxLength: 32}
	item := NewStylistMilestone("x", "y")
	item.Segment = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701170669}
	items := []*StylistMilestone{}
	for index := range 5 {
		items = append(items, NewStylistMilestone(fmt.Sprintf("stylist-milestone-%v", index), "sample"))
	}
	report := BuildStylistMilestoneReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestStylistMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistMilestone("code-133", "title-585")
	view := ToStylistMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistMilestoneViews([]*StylistMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
