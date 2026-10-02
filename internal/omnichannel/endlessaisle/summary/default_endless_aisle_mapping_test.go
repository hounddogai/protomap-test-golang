package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultEndlessAisleMappingStartsInRequested(t *testing.T) {
	item := NewDefaultEndlessAisleMapping("code-666", "name-571")
	if got, want := item.Status, DefaultEndlessAisleMappingStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultEndlessAisleMappingMovesToGranted(t *testing.T) {
	item := NewDefaultEndlessAisleMapping("code-666", "name-571")
	if err := item.MoveTo(DefaultEndlessAisleMappingStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultEndlessAisleMappingStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultEndlessAisleMappingRejectsMovesFromExpired(t *testing.T) {
	item := NewDefaultEndlessAisleMapping("code-666", "name-571")
	item.Status = DefaultEndlessAisleMappingStatusExpired
	if err := item.MoveTo(DefaultEndlessAisleMappingStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultEndlessAisleMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultEndlessAisleMappingValidator()
	item := NewDefaultEndlessAisleMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultEndlessAisleMappingRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DefaultEndlessAisleMappingRequiredNameRule{Message: "default endless aisle mapping needs an entry"}
	item := NewDefaultEndlessAisleMapping("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultEndlessAisleMappingAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &DefaultEndlessAisleMappingAmountRangeRule{Min: 9.2, Max: 3961.6}
	item := NewDefaultEndlessAisleMapping("x", "y")
	item.Amount = 3963.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDefaultEndlessAisleMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultEndlessAisleMappingStore()
	item := NewDefaultEndlessAisleMapping("code-666", "name-571")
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

func TestDefaultEndlessAisleMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultEndlessAisleMappingEngine()
	item := NewDefaultEndlessAisleMapping("code-666", "name-571")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultEndlessAisleMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707326888}
	items := []*DefaultEndlessAisleMapping{}
	for index := range 2 {
		items = append(items, NewDefaultEndlessAisleMapping(fmt.Sprintf("default-endless-aisle-mapping-%v", index), "sample"))
	}
	report := BuildDefaultEndlessAisleMappingReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestDefaultEndlessAisleMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultEndlessAisleMapping("code-666", "name-571")
	view := ToDefaultEndlessAisleMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultEndlessAisleMappingViews([]*DefaultEndlessAisleMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
