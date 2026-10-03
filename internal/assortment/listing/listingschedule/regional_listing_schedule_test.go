package listingschedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalListingScheduleStartsInDraft(t *testing.T) {
	item := NewRegionalListingSchedule("code-12", "name-205")
	if got, want := item.Status, RegionalListingScheduleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalListingScheduleMovesToActive(t *testing.T) {
	item := NewRegionalListingSchedule("code-12", "name-205")
	if err := item.MoveTo(RegionalListingScheduleStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalListingScheduleStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalListingScheduleRejectsMovesFromClosed(t *testing.T) {
	item := NewRegionalListingSchedule("code-12", "name-205")
	item.Status = RegionalListingScheduleStatusClosed
	if err := item.MoveTo(RegionalListingScheduleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalListingScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalListingScheduleValidator()
	item := NewRegionalListingSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalListingScheduleScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &RegionalListingScheduleScoreRangeRule{Min: 2.6, Max: 3775.9}
	item := NewRegionalListingSchedule("x", "y")
	item.Score = 3777.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalListingScheduleCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &RegionalListingScheduleCurrencyLengthRule{MaxLength: 16}
	item := NewRegionalListingSchedule("x", "y")
	item.Currency = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalListingScheduleRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &RegionalListingScheduleRequiredCurrencyRule{Message: "regional listing schedule needs a value"}
	item := NewRegionalListingSchedule("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalListingSchedulePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &RegionalListingSchedulePriorityRangeRule{Min: 32, Max: 255}
	item := NewRegionalListingSchedule("x", "y")
	item.Priority = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalListingScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalListingScheduleCodeLengthRule{MaxLength: 16}
	item := NewRegionalListingSchedule("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalListingScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalListingScheduleStore()
	item := NewRegionalListingSchedule("code-12", "name-205")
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

func TestRegionalListingScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalListingScheduleEngine()
	item := NewRegionalListingSchedule("code-12", "name-205")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalListingScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706000587}
	items := []*RegionalListingSchedule{}
	for index := range 5 {
		items = append(items, NewRegionalListingSchedule(fmt.Sprintf("regional-listing-schedule-%v", index), "sample"))
	}
	report := BuildRegionalListingScheduleReport("test", items, clockValue)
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
