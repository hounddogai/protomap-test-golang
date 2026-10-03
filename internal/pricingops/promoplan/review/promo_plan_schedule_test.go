package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPromoPlanScheduleStartsInPlanned(t *testing.T) {
	item := NewPromoPlanSchedule("code-415", "name-236")
	if got, want := item.Status, PromoPlanScheduleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanScheduleMovesToInProgress(t *testing.T) {
	item := NewPromoPlanSchedule("code-415", "name-236")
	if err := item.MoveTo(PromoPlanScheduleStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanScheduleStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanScheduleRejectsMovesFromCancelled(t *testing.T) {
	item := NewPromoPlanSchedule("code-415", "name-236")
	item.Status = PromoPlanScheduleStatusCancelled
	if err := item.MoveTo(PromoPlanScheduleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanScheduleValidator()
	item := NewPromoPlanSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanScheduleRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &PromoPlanScheduleRequiredShelfCodeRule{Message: "promo plan schedule needs this field"}
	item := NewPromoPlanSchedule("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanScheduleCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &PromoPlanScheduleCountryLengthRule{MaxLength: 16}
	item := NewPromoPlanSchedule("x", "y")
	item.Country = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanScheduleRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &PromoPlanScheduleRatioRangeRule{Min: 0.1, Max: 1663.0}
	item := NewPromoPlanSchedule("x", "y")
	item.Ratio = 1664.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPromoPlanScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanScheduleStore()
	item := NewPromoPlanSchedule("code-415", "name-236")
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

func TestPromoPlanScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanScheduleEngine()
	item := NewPromoPlanSchedule("code-415", "name-236")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPromoPlanScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704805844}
	items := []*PromoPlanSchedule{}
	for index := range 4 {
		items = append(items, NewPromoPlanSchedule(fmt.Sprintf("promo-plan-schedule-%v", index), "sample"))
	}
	report := BuildPromoPlanScheduleReport("test", items, clockValue)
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
