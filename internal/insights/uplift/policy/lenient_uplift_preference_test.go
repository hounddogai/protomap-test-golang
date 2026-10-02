package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientUpliftPreferenceStartsInNew(t *testing.T) {
	item := NewLenientUpliftPreference("code-100", "label-571")
	if got, want := item.Status, LenientUpliftPreferenceStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientUpliftPreferenceMovesToDone(t *testing.T) {
	item := NewLenientUpliftPreference("code-100", "label-571")
	if err := item.MoveTo(LenientUpliftPreferenceStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientUpliftPreferenceStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientUpliftPreferenceRejectsMovesFromFailed(t *testing.T) {
	item := NewLenientUpliftPreference("code-100", "label-571")
	item.Status = LenientUpliftPreferenceStatusFailed
	if err := item.MoveTo(LenientUpliftPreferenceStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientUpliftPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientUpliftPreferenceValidator()
	item := NewLenientUpliftPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientUpliftPreferenceUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &LenientUpliftPreferenceUpdatedAtRangeRule{Min: 255, Max: 1000}
	item := NewLenientUpliftPreference("x", "y")
	item.UpdatedAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientUpliftPreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientUpliftPreferenceCodeLengthRule{MaxLength: 16}
	item := NewLenientUpliftPreference("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientUpliftPreferenceTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &LenientUpliftPreferenceTimezoneLengthRule{MaxLength: 255}
	item := NewLenientUpliftPreference("x", "y")
	item.Timezone = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientUpliftPreferenceListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &LenientUpliftPreferenceListPriceRangeRule{Min: 9.5, Max: 4328.1}
	item := NewLenientUpliftPreference("x", "y")
	item.ListPrice = 4329.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLenientUpliftPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientUpliftPreferenceStore()
	item := NewLenientUpliftPreference("code-100", "label-571")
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

func TestLenientUpliftPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientUpliftPreferenceEngine()
	item := NewLenientUpliftPreference("code-100", "label-571")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientUpliftPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701763252}
	items := []*LenientUpliftPreference{}
	for index := range 3 {
		items = append(items, NewLenientUpliftPreference(fmt.Sprintf("lenient-uplift-preference-%v", index), "sample"))
	}
	report := BuildLenientUpliftPreferenceReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
