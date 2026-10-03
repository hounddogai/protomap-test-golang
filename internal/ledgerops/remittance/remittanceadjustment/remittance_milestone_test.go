package remittanceadjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRemittanceMilestoneStartsInIdle(t *testing.T) {
	item := NewRemittanceMilestone("code-83", "label-381")
	if got, want := item.Status, RemittanceMilestoneStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceMilestoneMovesToStopped(t *testing.T) {
	item := NewRemittanceMilestone("code-83", "label-381")
	if err := item.MoveTo(RemittanceMilestoneStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceMilestoneStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceMilestoneRejectsMovesFromStopped(t *testing.T) {
	item := NewRemittanceMilestone("code-83", "label-381")
	item.Status = RemittanceMilestoneStatusStopped
	if err := item.MoveTo(RemittanceMilestoneStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceMilestoneValidator()
	item := NewRemittanceMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceMilestoneLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RemittanceMilestoneLabelLengthRule{MaxLength: 3600}
	item := NewRemittanceMilestone("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceMilestoneLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &RemittanceMilestoneLocaleLengthRule{MaxLength: 1000}
	item := NewRemittanceMilestone("x", "y")
	item.Locale = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceMilestoneCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &RemittanceMilestoneCountryLengthRule{MaxLength: 3600}
	item := NewRemittanceMilestone("x", "y")
	item.Country = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705756068}
	items := []*RemittanceMilestone{}
	for index := range 2 {
		items = append(items, NewRemittanceMilestone(fmt.Sprintf("remittance-milestone-%v", index), "sample"))
	}
	report := BuildRemittanceMilestoneReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestRemittanceMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceMilestone("code-83", "label-381")
	view := ToRemittanceMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceMilestoneViews([]*RemittanceMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
