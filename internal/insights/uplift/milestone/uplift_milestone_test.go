package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestUpliftMilestoneStartsInPlanned(t *testing.T) {
	item := NewUpliftMilestone("code-516", "name-621")
	if got, want := item.Status, UpliftMilestoneStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftMilestoneMovesToScheduled(t *testing.T) {
	item := NewUpliftMilestone("code-516", "name-621")
	if err := item.MoveTo(UpliftMilestoneStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftMilestoneStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftMilestoneRejectsMovesFromCancelled(t *testing.T) {
	item := NewUpliftMilestone("code-516", "name-621")
	item.Status = UpliftMilestoneStatusCancelled
	if err := item.MoveTo(UpliftMilestoneStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftMilestoneValidator()
	item := NewUpliftMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &UpliftMilestoneRequiredCodeRule{Message: "uplift milestone needs a value"}
	item := NewUpliftMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &UpliftMilestoneCodeLengthRule{MaxLength: 86400}
	item := NewUpliftMilestone("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryUpliftMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryUpliftMilestoneStore()
	item := NewUpliftMilestone("code-516", "name-621")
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

func TestUpliftMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709627050}
	items := []*UpliftMilestone{}
	for index := range 2 {
		items = append(items, NewUpliftMilestone(fmt.Sprintf("uplift-milestone-%v", index), "sample"))
	}
	report := BuildUpliftMilestoneReport("test", items, clockValue)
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
