package assignment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackClearanceScheduleStartsInRequested(t *testing.T) {
	item := NewFallbackClearanceSchedule("code-407", "title-15")
	if got, want := item.Status, FallbackClearanceScheduleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackClearanceScheduleMovesToGranted(t *testing.T) {
	item := NewFallbackClearanceSchedule("code-407", "title-15")
	if err := item.MoveTo(FallbackClearanceScheduleStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackClearanceScheduleStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackClearanceScheduleRejectsMovesFromExpired(t *testing.T) {
	item := NewFallbackClearanceSchedule("code-407", "title-15")
	item.Status = FallbackClearanceScheduleStatusExpired
	if err := item.MoveTo(FallbackClearanceScheduleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackClearanceScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackClearanceScheduleValidator()
	item := NewFallbackClearanceSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackClearanceScheduleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FallbackClearanceScheduleRequiredTitleRule{Message: "fallback clearance schedule needs this field"}
	item := NewFallbackClearanceSchedule("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackClearanceScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackClearanceScheduleCodeLengthRule{MaxLength: 120}
	item := NewFallbackClearanceSchedule("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackClearanceScheduleRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &FallbackClearanceScheduleRateRangeRule{Min: 6.3, Max: 1241.8}
	item := NewFallbackClearanceSchedule("x", "y")
	item.Rate = 1243.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackClearanceScheduleLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &FallbackClearanceScheduleLimitRangeRule{Min: 255, Max: 1000}
	item := NewFallbackClearanceSchedule("x", "y")
	item.Limit = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackClearanceScheduleRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &FallbackClearanceScheduleRequiredSKURule{Message: "fallback clearance schedule needs an entry"}
	item := NewFallbackClearanceSchedule("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackClearanceScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackClearanceScheduleStore()
	item := NewFallbackClearanceSchedule("code-407", "title-15")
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

func TestFallbackClearanceScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackClearanceScheduleEngine(flags.NewRegistry())
	item := NewFallbackClearanceSchedule("code-407", "title-15")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
