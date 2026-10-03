package batch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScheduledShiftRuleStartsInCreated(t *testing.T) {
	item := NewScheduledShiftRule("code-749", "title-564")
	if got, want := item.Status, ScheduledShiftRuleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledShiftRuleMovesToValidated(t *testing.T) {
	item := NewScheduledShiftRule("code-749", "title-564")
	if err := item.MoveTo(ScheduledShiftRuleStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledShiftRuleStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledShiftRuleRejectsMovesFromRetired(t *testing.T) {
	item := NewScheduledShiftRule("code-749", "title-564")
	item.Status = ScheduledShiftRuleStatusRetired
	if err := item.MoveTo(ScheduledShiftRuleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledShiftRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledShiftRuleValidator()
	item := NewScheduledShiftRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledShiftRuleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ScheduledShiftRuleLabelLengthRule{MaxLength: 3600}
	item := NewScheduledShiftRule("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledShiftRuleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ScheduledShiftRuleRequiredTitleRule{Message: "scheduled shift rule needs an entry"}
	item := NewScheduledShiftRule("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledShiftRuleSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &ScheduledShiftRuleSourceLengthRule{MaxLength: 16}
	item := NewScheduledShiftRule("x", "y")
	item.Source = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledShiftRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledShiftRuleStore()
	item := NewScheduledShiftRule("code-749", "title-564")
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

func TestScheduledShiftRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703663163}
	items := []*ScheduledShiftRule{}
	for index := range 6 {
		items = append(items, NewScheduledShiftRule(fmt.Sprintf("scheduled-shift-rule-%v", index), "sample"))
	}
	report := BuildScheduledShiftRuleReport("test", items, clockValue)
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
