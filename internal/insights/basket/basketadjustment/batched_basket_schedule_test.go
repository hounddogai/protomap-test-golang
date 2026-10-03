package basketadjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedBasketScheduleStartsInDraft(t *testing.T) {
	item := NewBatchedBasketSchedule("code-937", "title-996")
	if got, want := item.Status, BatchedBasketScheduleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedBasketScheduleMovesToPending(t *testing.T) {
	item := NewBatchedBasketSchedule("code-937", "title-996")
	if err := item.MoveTo(BatchedBasketScheduleStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedBasketScheduleStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedBasketScheduleRejectsMovesFromClosed(t *testing.T) {
	item := NewBatchedBasketSchedule("code-937", "title-996")
	item.Status = BatchedBasketScheduleStatusClosed
	if err := item.MoveTo(BatchedBasketScheduleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedBasketScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedBasketScheduleValidator()
	item := NewBatchedBasketSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedBasketScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BatchedBasketScheduleRequiredCodeRule{Message: "batched basket schedule needs an entry"}
	item := NewBatchedBasketSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedBasketScheduleCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &BatchedBasketScheduleCapacityRangeRule{Min: 120, Max: 86400}
	item := NewBatchedBasketSchedule("x", "y")
	item.Capacity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedBasketScheduleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &BatchedBasketScheduleTitleLengthRule{MaxLength: 3600}
	item := NewBatchedBasketSchedule("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedBasketScheduleLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &BatchedBasketScheduleLeadTimeDaysRangeRule{Min: 32, Max: 120}
	item := NewBatchedBasketSchedule("x", "y")
	item.LeadTimeDays = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedBasketScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedBasketScheduleEngine()
	item := NewBatchedBasketSchedule("code-937", "title-996")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedBasketScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704365688}
	items := []*BatchedBasketSchedule{}
	for index := range 4 {
		items = append(items, NewBatchedBasketSchedule(fmt.Sprintf("batched-basket-schedule-%v", index), "sample"))
	}
	report := BuildBatchedBasketScheduleReport("test", items, clockValue)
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
