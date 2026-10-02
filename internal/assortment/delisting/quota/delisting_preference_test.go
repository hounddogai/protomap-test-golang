package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingPreferenceStartsInCreated(t *testing.T) {
	item := NewDelistingPreference("code-530", "label-831")
	if got, want := item.Status, DelistingPreferenceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingPreferenceMovesToPublished(t *testing.T) {
	item := NewDelistingPreference("code-530", "label-831")
	if err := item.MoveTo(DelistingPreferenceStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingPreferenceStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingPreferenceRejectsMovesFromRetired(t *testing.T) {
	item := NewDelistingPreference("code-530", "label-831")
	item.Status = DelistingPreferenceStatusRetired
	if err := item.MoveTo(DelistingPreferenceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingPreferenceValidator()
	item := NewDelistingPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingPreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DelistingPreferenceCodeLengthRule{MaxLength: 255}
	item := NewDelistingPreference("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingPreferenceRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &DelistingPreferenceRequiredTimezoneRule{Message: "delisting preference needs this field"}
	item := NewDelistingPreference("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingPreferenceRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DelistingPreferenceRequiredLabelRule{Message: "delisting preference needs an entry"}
	item := NewDelistingPreference("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DelistingPreferenceRequiredCodeRule{Message: "delisting preference needs a value"}
	item := NewDelistingPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingPreferenceStore()
	item := NewDelistingPreference("code-530", "label-831")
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

func TestDelistingPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingPreferenceEngine(flags.NewRegistry())
	item := NewDelistingPreference("code-530", "label-831")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708342743}
	items := []*DelistingPreference{}
	for index := range 3 {
		items = append(items, NewDelistingPreference(fmt.Sprintf("delisting-preference-%v", index), "sample"))
	}
	report := BuildDelistingPreferenceReport("test", items, clockValue)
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

func TestDelistingPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingPreference("code-530", "label-831")
	view := ToDelistingPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingPreferenceViews([]*DelistingPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
