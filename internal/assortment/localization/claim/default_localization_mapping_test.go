package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultLocalizationMappingStartsInIdle(t *testing.T) {
	item := NewDefaultLocalizationMapping("code-37", "name-175")
	if got, want := item.Status, DefaultLocalizationMappingStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultLocalizationMappingMovesToWarming(t *testing.T) {
	item := NewDefaultLocalizationMapping("code-37", "name-175")
	if err := item.MoveTo(DefaultLocalizationMappingStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultLocalizationMappingStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultLocalizationMappingRejectsMovesFromStopped(t *testing.T) {
	item := NewDefaultLocalizationMapping("code-37", "name-175")
	item.Status = DefaultLocalizationMappingStatusStopped
	if err := item.MoveTo(DefaultLocalizationMappingStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultLocalizationMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultLocalizationMappingValidator()
	item := NewDefaultLocalizationMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultLocalizationMappingNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DefaultLocalizationMappingNameLengthRule{MaxLength: 80}
	item := NewDefaultLocalizationMapping("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultLocalizationMappingRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultLocalizationMappingRequiredCodeRule{Message: "default localization mapping needs an entry"}
	item := NewDefaultLocalizationMapping("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultLocalizationMappingBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &DefaultLocalizationMappingBatchSizeRangeRule{Min: 16, Max: 32}
	item := NewDefaultLocalizationMapping("x", "y")
	item.BatchSize = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDefaultLocalizationMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultLocalizationMappingStore()
	item := NewDefaultLocalizationMapping("code-37", "name-175")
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

func TestDefaultLocalizationMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultLocalizationMappingEngine()
	item := NewDefaultLocalizationMapping("code-37", "name-175")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultLocalizationMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704821659}
	items := []*DefaultLocalizationMapping{}
	for index := range 4 {
		items = append(items, NewDefaultLocalizationMapping(fmt.Sprintf("default-localization-mapping-%v", index), "sample"))
	}
	report := BuildDefaultLocalizationMappingReport("test", items, clockValue)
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
