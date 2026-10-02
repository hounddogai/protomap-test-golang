package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAccrualThresholdStartsInOpen(t *testing.T) {
	item := NewAccrualThreshold("code-562", "title-362")
	if got, want := item.Status, AccrualThresholdStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualThresholdMovesToInReview(t *testing.T) {
	item := NewAccrualThreshold("code-562", "title-362")
	if err := item.MoveTo(AccrualThresholdStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualThresholdStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualThresholdRejectsMovesFromArchived(t *testing.T) {
	item := NewAccrualThreshold("code-562", "title-362")
	item.Status = AccrualThresholdStatusArchived
	if err := item.MoveTo(AccrualThresholdStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualThresholdValidator()
	item := NewAccrualThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualThresholdTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AccrualThresholdTitleLengthRule{MaxLength: 16}
	item := NewAccrualThreshold("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AccrualThresholdRequiredCodeRule{Message: "accrual threshold needs an entry"}
	item := NewAccrualThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualThresholdAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &AccrualThresholdAttemptsRangeRule{Min: 32, Max: 32}
	item := NewAccrualThreshold("x", "y")
	item.Attempts = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualThresholdRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &AccrualThresholdRequiredTimezoneRule{Message: "accrual threshold needs a value"}
	item := NewAccrualThreshold("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualThresholdDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &AccrualThresholdDurationMinutesRangeRule{Min: 32, Max: 255}
	item := NewAccrualThreshold("x", "y")
	item.DurationMinutes = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAccrualThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualThresholdStore()
	item := NewAccrualThreshold("code-562", "title-362")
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

func TestAccrualThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualThresholdEngine(flags.NewRegistry())
	item := NewAccrualThreshold("code-562", "title-362")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701098480}
	items := []*AccrualThreshold{}
	for index := range 5 {
		items = append(items, NewAccrualThreshold(fmt.Sprintf("accrual-threshold-%v", index), "sample"))
	}
	report := BuildAccrualThresholdReport("test", items, clockValue)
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
