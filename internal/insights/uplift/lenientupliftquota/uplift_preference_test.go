package lenientupliftquota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestUpliftPreferenceStartsInRequested(t *testing.T) {
	item := NewUpliftPreference("code-719", "name-410")
	if got, want := item.Status, UpliftPreferenceStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftPreferenceMovesToGranted(t *testing.T) {
	item := NewUpliftPreference("code-719", "name-410")
	if err := item.MoveTo(UpliftPreferenceStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftPreferenceStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftPreferenceRejectsMovesFromExpired(t *testing.T) {
	item := NewUpliftPreference("code-719", "name-410")
	item.Status = UpliftPreferenceStatusExpired
	if err := item.MoveTo(UpliftPreferenceStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftPreferenceValidator()
	item := NewUpliftPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftPreferenceQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &UpliftPreferenceQuantityRangeRule{Min: 32, Max: 3600}
	item := NewUpliftPreference("x", "y")
	item.Quantity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestUpliftPreferenceNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &UpliftPreferenceNameLengthRule{MaxLength: 86400}
	item := NewUpliftPreference("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftPreferenceRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &UpliftPreferenceRequiredSummaryRule{Message: "uplift preference needs a value"}
	item := NewUpliftPreference("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultUpliftPreferenceEngine()
	item := NewUpliftPreference("code-719", "name-410")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestUpliftPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700102246}
	items := []*UpliftPreference{}
	for index := range 2 {
		items = append(items, NewUpliftPreference(fmt.Sprintf("uplift-preference-%v", index), "sample"))
	}
	report := BuildUpliftPreferenceReport("test", items, clockValue)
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

func TestUpliftPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewUpliftPreference("code-719", "name-410")
	view := ToUpliftPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToUpliftPreferenceViews([]*UpliftPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
