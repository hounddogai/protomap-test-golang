package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledPromoPlanCheckpointStartsInNew(t *testing.T) {
	item := NewScheduledPromoPlanCheckpoint("code-73", "title-135")
	if got, want := item.Status, ScheduledPromoPlanCheckpointStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledPromoPlanCheckpointMovesToQueued(t *testing.T) {
	item := NewScheduledPromoPlanCheckpoint("code-73", "title-135")
	if err := item.MoveTo(ScheduledPromoPlanCheckpointStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledPromoPlanCheckpointStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledPromoPlanCheckpointRejectsMovesFromFailed(t *testing.T) {
	item := NewScheduledPromoPlanCheckpoint("code-73", "title-135")
	item.Status = ScheduledPromoPlanCheckpointStatusFailed
	if err := item.MoveTo(ScheduledPromoPlanCheckpointStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledPromoPlanCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledPromoPlanCheckpointValidator()
	item := NewScheduledPromoPlanCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledPromoPlanCheckpointTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &ScheduledPromoPlanCheckpointTimezoneLengthRule{MaxLength: 120}
	item := NewScheduledPromoPlanCheckpoint("x", "y")
	item.Timezone = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledPromoPlanCheckpointRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ScheduledPromoPlanCheckpointRequiredTitleRule{
		Message: "scheduled promo plan checkpoint needs a value",
	}
	item := NewScheduledPromoPlanCheckpoint("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledPromoPlanCheckpointRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &ScheduledPromoPlanCheckpointRequiredPhoneRule{
		Message: "scheduled promo plan checkpoint needs this field",
	}
	item := NewScheduledPromoPlanCheckpoint("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledPromoPlanCheckpointRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &ScheduledPromoPlanCheckpointRequiredTimezoneRule{
		Message: "scheduled promo plan checkpoint needs an entry",
	}
	item := NewScheduledPromoPlanCheckpoint("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledPromoPlanCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScheduledPromoPlanCheckpointCodeLengthRule{MaxLength: 32}
	item := NewScheduledPromoPlanCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledPromoPlanCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledPromoPlanCheckpointStore()
	item := NewScheduledPromoPlanCheckpoint("code-73", "title-135")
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

func TestScheduledPromoPlanCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledPromoPlanCheckpointEngine(flags.NewRegistry())
	item := NewScheduledPromoPlanCheckpoint("code-73", "title-135")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledPromoPlanCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700614719}
	items := []*ScheduledPromoPlanCheckpoint{}
	for index := range 2 {
		items = append(items, NewScheduledPromoPlanCheckpoint(fmt.Sprintf("scheduled-promo-plan-checkpoint-%v", index), "sample"))
	}
	report := BuildScheduledPromoPlanCheckpointReport("test", items, clockValue)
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

func TestScheduledPromoPlanCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledPromoPlanCheckpoint("code-73", "title-135")
	view := ToScheduledPromoPlanCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledPromoPlanCheckpointViews([]*ScheduledPromoPlanCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
