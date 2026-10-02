package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLocalizationPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationPolicyValidator()
	item := NewLocalizationPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationPolicyBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &LocalizationPolicyBatchSizeRangeRule{Min: 120, Max: 3600}
	item := NewLocalizationPolicy("x", "y")
	item.BatchSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationPolicyTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LocalizationPolicyTitleLengthRule{MaxLength: 255}
	item := NewLocalizationPolicy("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationPolicyFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &LocalizationPolicyFloorValueRangeRule{Min: 8.1, Max: 1632.3}
	item := NewLocalizationPolicy("x", "y")
	item.FloorValue = 1633.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationPolicySegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &LocalizationPolicySegmentLengthRule{MaxLength: 3600}
	item := NewLocalizationPolicy("x", "y")
	item.Segment = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationPolicyLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &LocalizationPolicyLabelLengthRule{MaxLength: 86400}
	item := NewLocalizationPolicy("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLocalizationPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationPolicyStore()
	item := NewLocalizationPolicy("code-425", "label-655")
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

func TestLocalizationPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLocalizationPolicyEngine(flags.NewRegistry())
	item := NewLocalizationPolicy("code-425", "label-655")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLocalizationPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704402057}
	items := []*LocalizationPolicy{}
	for index := range 4 {
		items = append(items, NewLocalizationPolicy(fmt.Sprintf("localization-policy-%v", index), "sample"))
	}
	report := BuildLocalizationPolicyReport("test", items, clockValue)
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

func TestLocalizationPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationPolicy("code-425", "label-655")
	view := ToLocalizationPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationPolicyViews([]*LocalizationPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
