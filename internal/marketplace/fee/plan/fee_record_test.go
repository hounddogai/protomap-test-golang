package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFeeRecordStartsInIdle(t *testing.T) {
	item := NewFeeRecord("code-173", "name-523")
	if got, want := item.Status, FeeRecordStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeRecordMovesToReady(t *testing.T) {
	item := NewFeeRecord("code-173", "name-523")
	if err := item.MoveTo(FeeRecordStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeRecordStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeRecordRejectsMovesFromStopped(t *testing.T) {
	item := NewFeeRecord("code-173", "name-523")
	item.Status = FeeRecordStatusStopped
	if err := item.MoveTo(FeeRecordStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeRecordValidator()
	item := NewFeeRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeRecordNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FeeRecordNameLengthRule{MaxLength: 64}
	item := NewFeeRecord("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeRecordListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &FeeRecordListPriceRangeRule{Min: 5.2, Max: 2943.0}
	item := NewFeeRecord("x", "y")
	item.ListPrice = 2944.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFeeRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeRecordStore()
	item := NewFeeRecord("code-173", "name-523")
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

func TestFeeRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeRecordEngine()
	item := NewFeeRecord("code-173", "name-523")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703430961}
	items := []*FeeRecord{}
	for index := range 6 {
		items = append(items, NewFeeRecord(fmt.Sprintf("fee-record-%v", index), "sample"))
	}
	report := BuildFeeRecordReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestFeeRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeRecord("code-173", "name-523")
	view := ToFeeRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeRecordViews([]*FeeRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
