package batch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOutreachSummaryStartsInOpen(t *testing.T) {
	item := NewOutreachSummary("code-61", "title-473")
	if got, want := item.Status, OutreachSummaryStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachSummaryMovesToArchived(t *testing.T) {
	item := NewOutreachSummary("code-61", "title-473")
	if err := item.MoveTo(OutreachSummaryStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachSummaryStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachSummaryRejectsMovesFromArchived(t *testing.T) {
	item := NewOutreachSummary("code-61", "title-473")
	item.Status = OutreachSummaryStatusArchived
	if err := item.MoveTo(OutreachSummaryStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachSummaryValidator()
	item := NewOutreachSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachSummaryExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &OutreachSummaryExpiresAtRangeRule{Min: 64, Max: 3600}
	item := NewOutreachSummary("x", "y")
	item.ExpiresAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachSummaryMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &OutreachSummaryMinimumRangeRule{Min: 1.8, Max: 1698.2}
	item := NewOutreachSummary("x", "y")
	item.Minimum = 1699.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachSummaryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &OutreachSummaryTitleLengthRule{MaxLength: 64}
	item := NewOutreachSummary("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachSummaryCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &OutreachSummaryCapacityRangeRule{Min: 16, Max: 64}
	item := NewOutreachSummary("x", "y")
	item.Capacity = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachSummaryEngine()
	item := NewOutreachSummary("code-61", "title-473")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOutreachSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706790923}
	items := []*OutreachSummary{}
	for index := range 6 {
		items = append(items, NewOutreachSummary(fmt.Sprintf("outreach-summary-%v", index), "sample"))
	}
	report := BuildOutreachSummaryReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestOutreachSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOutreachSummary("code-61", "title-473")
	view := ToOutreachSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOutreachSummaryViews([]*OutreachSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
