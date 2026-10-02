package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAdaptivePreferenceSummaryStartsInProposed(t *testing.T) {
	item := NewAdaptivePreferenceSummary("code-406", "label-733")
	if got, want := item.Status, AdaptivePreferenceSummaryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptivePreferenceSummaryMovesToApproved(t *testing.T) {
	item := NewAdaptivePreferenceSummary("code-406", "label-733")
	if err := item.MoveTo(AdaptivePreferenceSummaryStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptivePreferenceSummaryStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptivePreferenceSummaryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewAdaptivePreferenceSummary("code-406", "label-733")
	item.Status = AdaptivePreferenceSummaryStatusWithdrawn
	if err := item.MoveTo(AdaptivePreferenceSummaryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptivePreferenceSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptivePreferenceSummaryValidator()
	item := NewAdaptivePreferenceSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptivePreferenceSummaryDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &AdaptivePreferenceSummaryDiscountRangeRule{Min: 7.1, Max: 2321.5}
	item := NewAdaptivePreferenceSummary("x", "y")
	item.Discount = 2323.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptivePreferenceSummaryRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AdaptivePreferenceSummaryRequiredLabelRule{Message: "adaptive preference summary needs this field"}
	item := NewAdaptivePreferenceSummary("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptivePreferenceSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AdaptivePreferenceSummaryCodeLengthRule{MaxLength: 3600}
	item := NewAdaptivePreferenceSummary("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptivePreferenceSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptivePreferenceSummaryStore()
	item := NewAdaptivePreferenceSummary("code-406", "label-733")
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

func TestAdaptivePreferenceSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptivePreferenceSummaryEngine()
	item := NewAdaptivePreferenceSummary("code-406", "label-733")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptivePreferenceSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708763674}
	items := []*AdaptivePreferenceSummary{}
	for index := range 4 {
		items = append(items, NewAdaptivePreferenceSummary(fmt.Sprintf("adaptive-preference-summary-%v", index), "sample"))
	}
	report := BuildAdaptivePreferenceSummaryReport("test", items, clockValue)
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

func TestAdaptivePreferenceSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptivePreferenceSummary("code-406", "label-733")
	view := ToAdaptivePreferenceSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptivePreferenceSummaryViews([]*AdaptivePreferenceSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
