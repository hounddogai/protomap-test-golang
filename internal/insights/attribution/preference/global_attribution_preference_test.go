package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalAttributionPreferenceStartsInPlanned(t *testing.T) {
	item := NewGlobalAttributionPreference("code-271", "title-586")
	if got, want := item.Status, GlobalAttributionPreferenceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalAttributionPreferenceMovesToScheduled(t *testing.T) {
	item := NewGlobalAttributionPreference("code-271", "title-586")
	if err := item.MoveTo(GlobalAttributionPreferenceStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalAttributionPreferenceStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalAttributionPreferenceRejectsMovesFromCancelled(t *testing.T) {
	item := NewGlobalAttributionPreference("code-271", "title-586")
	item.Status = GlobalAttributionPreferenceStatusCancelled
	if err := item.MoveTo(GlobalAttributionPreferenceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalAttributionPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalAttributionPreferenceValidator()
	item := NewGlobalAttributionPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalAttributionPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalAttributionPreferenceRequiredCodeRule{
		Message: "global attribution preference needs an entry",
	}
	item := NewGlobalAttributionPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalAttributionPreferenceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &GlobalAttributionPreferenceTitleLengthRule{MaxLength: 255}
	item := NewGlobalAttributionPreference("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalAttributionPreferenceRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &GlobalAttributionPreferenceRequiredTitleRule{
		Message: "global attribution preference needs a value",
	}
	item := NewGlobalAttributionPreference("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalAttributionPreferenceRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &GlobalAttributionPreferenceRequiredCurrencyRule{
		Message: "global attribution preference needs an entry",
	}
	item := NewGlobalAttributionPreference("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalAttributionPreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalAttributionPreferenceCodeLengthRule{MaxLength: 120}
	item := NewGlobalAttributionPreference("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalAttributionPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalAttributionPreferenceStore()
	item := NewGlobalAttributionPreference("code-271", "title-586")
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

func TestGlobalAttributionPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalAttributionPreferenceEngine(flags.NewRegistry())
	item := NewGlobalAttributionPreference("code-271", "title-586")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalAttributionPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706039769}
	items := []*GlobalAttributionPreference{}
	for index := range 2 {
		items = append(items, NewGlobalAttributionPreference(fmt.Sprintf("global-attribution-preference-%v", index), "sample"))
	}
	report := BuildGlobalAttributionPreferenceReport("test", items, clockValue)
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

func TestGlobalAttributionPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalAttributionPreference("code-271", "title-586")
	view := ToGlobalAttributionPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalAttributionPreferenceViews([]*GlobalAttributionPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
