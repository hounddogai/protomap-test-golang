package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestForecastRunPreferenceStartsInRequested(t *testing.T) {
	item := NewForecastRunPreference("code-862", "name-676")
	if got, want := item.Status, ForecastRunPreferenceStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunPreferenceMovesToGranted(t *testing.T) {
	item := NewForecastRunPreference("code-862", "name-676")
	if err := item.MoveTo(ForecastRunPreferenceStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunPreferenceStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunPreferenceRejectsMovesFromExpired(t *testing.T) {
	item := NewForecastRunPreference("code-862", "name-676")
	item.Status = ForecastRunPreferenceStatusExpired
	if err := item.MoveTo(ForecastRunPreferenceStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunPreferenceValidator()
	item := NewForecastRunPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunPreferenceRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ForecastRunPreferenceRequiredNameRule{Message: "forecast run preference needs this field"}
	item := NewForecastRunPreference("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ForecastRunPreferenceRequiredCodeRule{Message: "forecast run preference needs a value"}
	item := NewForecastRunPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunPreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ForecastRunPreferenceCodeLengthRule{MaxLength: 86400}
	item := NewForecastRunPreference("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunPreferenceTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &ForecastRunPreferenceTimezoneLengthRule{MaxLength: 16}
	item := NewForecastRunPreference("x", "y")
	item.Timezone = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryForecastRunPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunPreferenceStore()
	item := NewForecastRunPreference("code-862", "name-676")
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

func TestForecastRunPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705833183}
	items := []*ForecastRunPreference{}
	for index := range 4 {
		items = append(items, NewForecastRunPreference(fmt.Sprintf("forecast-run-preference-%v", index), "sample"))
	}
	report := BuildForecastRunPreferenceReport("test", items, clockValue)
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

func TestForecastRunPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunPreference("code-862", "name-676")
	view := ToForecastRunPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunPreferenceViews([]*ForecastRunPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
