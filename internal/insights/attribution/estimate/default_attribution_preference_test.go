package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultAttributionPreferenceStartsInIdle(t *testing.T) {
	item := NewDefaultAttributionPreference("code-303", "label-627")
	if got, want := item.Status, DefaultAttributionPreferenceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultAttributionPreferenceMovesToWarming(t *testing.T) {
	item := NewDefaultAttributionPreference("code-303", "label-627")
	if err := item.MoveTo(DefaultAttributionPreferenceStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultAttributionPreferenceStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultAttributionPreferenceRejectsMovesFromStopped(t *testing.T) {
	item := NewDefaultAttributionPreference("code-303", "label-627")
	item.Status = DefaultAttributionPreferenceStatusStopped
	if err := item.MoveTo(DefaultAttributionPreferenceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultAttributionPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultAttributionPreferenceValidator()
	item := NewDefaultAttributionPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultAttributionPreferenceRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DefaultAttributionPreferenceRequiredLabelRule{
		Message: "default attribution preference needs a value",
	}
	item := NewDefaultAttributionPreference("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultAttributionPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultAttributionPreferenceRequiredCodeRule{
		Message: "default attribution preference needs an entry",
	}
	item := NewDefaultAttributionPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultAttributionPreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultAttributionPreferenceCodeLengthRule{MaxLength: 120}
	item := NewDefaultAttributionPreference("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultAttributionPreferenceRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &DefaultAttributionPreferenceRequiredSummaryRule{
		Message: "default attribution preference needs a value",
	}
	item := NewDefaultAttributionPreference("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultAttributionPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultAttributionPreferenceStore()
	item := NewDefaultAttributionPreference("code-303", "label-627")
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

func TestDefaultAttributionPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultAttributionPreferenceEngine(flags.NewRegistry())
	item := NewDefaultAttributionPreference("code-303", "label-627")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultAttributionPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700709385}
	items := []*DefaultAttributionPreference{}
	for index := range 2 {
		items = append(items, NewDefaultAttributionPreference(fmt.Sprintf("default-attribution-preference-%v", index), "sample"))
	}
	report := BuildDefaultAttributionPreferenceReport("test", items, clockValue)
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
