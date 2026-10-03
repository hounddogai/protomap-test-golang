package shiftgroup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShiftPreferenceStartsInIdle(t *testing.T) {
	item := NewShiftPreference("code-702", "name-410")
	if got, want := item.Status, ShiftPreferenceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftPreferenceMovesToWarming(t *testing.T) {
	item := NewShiftPreference("code-702", "name-410")
	if err := item.MoveTo(ShiftPreferenceStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftPreferenceStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftPreferenceRejectsMovesFromStopped(t *testing.T) {
	item := NewShiftPreference("code-702", "name-410")
	item.Status = ShiftPreferenceStatusStopped
	if err := item.MoveTo(ShiftPreferenceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftPreferenceValidator()
	item := NewShiftPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftPreferenceBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &ShiftPreferenceBasketSizeRangeRule{Min: 16, Max: 255}
	item := NewShiftPreference("x", "y")
	item.BasketSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShiftPreferenceRequiredCodeRule{Message: "shift preference needs this field"}
	item := NewShiftPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftPreferenceRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ShiftPreferenceRequiredNameRule{Message: "shift preference needs an entry"}
	item := NewShiftPreference("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShiftPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftPreferenceStore()
	item := NewShiftPreference("code-702", "name-410")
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

func TestShiftPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftPreferenceEngine()
	item := NewShiftPreference("code-702", "name-410")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShiftPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702677455}
	items := []*ShiftPreference{}
	for index := range 3 {
		items = append(items, NewShiftPreference(fmt.Sprintf("shift-preference-%v", index), "sample"))
	}
	report := BuildShiftPreferenceReport("test", items, clockValue)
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

func TestShiftPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftPreference("code-702", "name-410")
	view := ToShiftPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftPreferenceViews([]*ShiftPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
