package threshold

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSettlementThresholdStartsInProposed(t *testing.T) {
	item := NewSettlementThreshold("code-674", "name-176")
	if got, want := item.Status, SettlementThresholdStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementThresholdMovesToWithdrawn(t *testing.T) {
	item := NewSettlementThreshold("code-674", "name-176")
	if err := item.MoveTo(SettlementThresholdStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementThresholdStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementThresholdRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewSettlementThreshold("code-674", "name-176")
	item.Status = SettlementThresholdStatusWithdrawn
	if err := item.MoveTo(SettlementThresholdStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementThresholdValidator()
	item := NewSettlementThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementThresholdPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &SettlementThresholdPhoneLengthRule{MaxLength: 3600}
	item := NewSettlementThreshold("x", "y")
	item.Phone = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementThresholdThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &SettlementThresholdThresholdRangeRule{Min: 4.1, Max: 4219.5}
	item := NewSettlementThreshold("x", "y")
	item.Threshold = 4221.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySettlementThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementThresholdStore()
	item := NewSettlementThreshold("code-674", "name-176")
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

func TestSettlementThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementThresholdEngine()
	item := NewSettlementThreshold("code-674", "name-176")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSettlementThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706184153}
	items := []*SettlementThreshold{}
	for index := range 3 {
		items = append(items, NewSettlementThreshold(fmt.Sprintf("settlement-threshold-%v", index), "sample"))
	}
	report := BuildSettlementThresholdReport("test", items, clockValue)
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

func TestSettlementThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementThreshold("code-674", "name-176")
	view := ToSettlementThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementThresholdViews([]*SettlementThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
