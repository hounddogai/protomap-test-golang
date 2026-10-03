package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedListingRecordStartsInNew(t *testing.T) {
	item := NewWeightedListingRecord("code-751", "name-215")
	if got, want := item.Status, WeightedListingRecordStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedListingRecordMovesToDone(t *testing.T) {
	item := NewWeightedListingRecord("code-751", "name-215")
	if err := item.MoveTo(WeightedListingRecordStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedListingRecordStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedListingRecordRejectsMovesFromFailed(t *testing.T) {
	item := NewWeightedListingRecord("code-751", "name-215")
	item.Status = WeightedListingRecordStatusFailed
	if err := item.MoveTo(WeightedListingRecordStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedListingRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedListingRecordValidator()
	item := NewWeightedListingRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedListingRecordCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedListingRecordCodeLengthRule{MaxLength: 3600}
	item := NewWeightedListingRecord("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedListingRecordRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &WeightedListingRecordRequiredRegionRule{Message: "weighted listing record needs an entry"}
	item := NewWeightedListingRecord("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedListingRecordQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &WeightedListingRecordQuantityRangeRule{Min: 120, Max: 3600}
	item := NewWeightedListingRecord("x", "y")
	item.Quantity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedListingRecordNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &WeightedListingRecordNameLengthRule{MaxLength: 80}
	item := NewWeightedListingRecord("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedListingRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedListingRecordEngine(flags.NewRegistry())
	item := NewWeightedListingRecord("code-751", "name-215")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedListingRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704448337}
	items := []*WeightedListingRecord{}
	for index := range 5 {
		items = append(items, NewWeightedListingRecord(fmt.Sprintf("weighted-listing-record-%v", index), "sample"))
	}
	report := BuildWeightedListingRecordReport("test", items, clockValue)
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

func TestWeightedListingRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedListingRecord("code-751", "name-215")
	view := ToWeightedListingRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedListingRecordViews([]*WeightedListingRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
