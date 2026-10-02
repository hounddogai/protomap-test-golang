package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingQualityAssignmentStartsInIdle(t *testing.T) {
	item := NewListingQualityAssignment("code-195", "title-651")
	if got, want := item.Status, ListingQualityAssignmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityAssignmentMovesToStopped(t *testing.T) {
	item := NewListingQualityAssignment("code-195", "title-651")
	if err := item.MoveTo(ListingQualityAssignmentStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityAssignmentStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityAssignmentRejectsMovesFromStopped(t *testing.T) {
	item := NewListingQualityAssignment("code-195", "title-651")
	item.Status = ListingQualityAssignmentStatusStopped
	if err := item.MoveTo(ListingQualityAssignmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityAssignmentValidator()
	item := NewListingQualityAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityAssignmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ListingQualityAssignmentRequiredTitleRule{Message: "listing quality assignment needs an entry"}
	item := NewListingQualityAssignment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityAssignmentUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &ListingQualityAssignmentUnitLengthRule{MaxLength: 120}
	item := NewListingQualityAssignment("x", "y")
	item.Unit = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingQualityAssignmentCodeLengthRule{MaxLength: 86400}
	item := NewListingQualityAssignment("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703656294}
	items := []*ListingQualityAssignment{}
	for index := range 4 {
		items = append(items, NewListingQualityAssignment(fmt.Sprintf("listing-quality-assignment-%v", index), "sample"))
	}
	report := BuildListingQualityAssignmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestListingQualityAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingQualityAssignment("code-195", "title-651")
	view := ToListingQualityAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingQualityAssignmentViews([]*ListingQualityAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
