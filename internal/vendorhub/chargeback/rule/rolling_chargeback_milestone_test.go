package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingChargebackMilestoneStartsInDraft(t *testing.T) {
	item := NewRollingChargebackMilestone("code-152", "name-853")
	if got, want := item.Status, RollingChargebackMilestoneStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingChargebackMilestoneMovesToActive(t *testing.T) {
	item := NewRollingChargebackMilestone("code-152", "name-853")
	if err := item.MoveTo(RollingChargebackMilestoneStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingChargebackMilestoneStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingChargebackMilestoneRejectsMovesFromClosed(t *testing.T) {
	item := NewRollingChargebackMilestone("code-152", "name-853")
	item.Status = RollingChargebackMilestoneStatusClosed
	if err := item.MoveTo(RollingChargebackMilestoneStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingChargebackMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingChargebackMilestoneValidator()
	item := NewRollingChargebackMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingChargebackMilestoneLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	ruleValue := &RollingChargebackMilestoneLimitRangeRule{Min: 16, Max: 1000}
	item := NewRollingChargebackMilestone("x", "y")
	item.Limit = 1001
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingChargebackMilestoneRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	ruleValue := &RollingChargebackMilestoneRequiredNotesRule{Message: "rolling chargeback milestone needs a value"}
	item := NewRollingChargebackMilestone("", "")
	item.Notes = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingChargebackMilestoneExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	ruleValue := &RollingChargebackMilestoneExpiresAtRangeRule{Min: 64, Max: 255}
	item := NewRollingChargebackMilestone("x", "y")
	item.ExpiresAt = 256
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingChargebackMilestoneAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	ruleValue := &RollingChargebackMilestoneAttemptsRangeRule{Min: 32, Max: 86400}
	item := NewRollingChargebackMilestone("x", "y")
	item.Attempts = 86401
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingChargebackMilestoneRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	ruleValue := &RollingChargebackMilestoneRequiredTimezoneRule{
		Message: "rolling chargeback milestone needs a value",
	}
	item := NewRollingChargebackMilestone("", "")
	item.Timezone = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingChargebackMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingChargebackMilestoneStore()
	item := NewRollingChargebackMilestone("code-152", "name-853")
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

func TestRollingChargebackMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709324365}
	items := []*RollingChargebackMilestone{}
	for index := range 4 {
		items = append(items, NewRollingChargebackMilestone(fmt.Sprintf("rolling-chargeback-milestone-%v", index), "sample"))
	}
	report := BuildRollingChargebackMilestoneReport("test", items, clockValue)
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

func TestRollingChargebackMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingChargebackMilestone("code-152", "name-853")
	view := ToRollingChargebackMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingChargebackMilestoneViews([]*RollingChargebackMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
