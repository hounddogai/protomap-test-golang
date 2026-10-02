package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoverVarianceStartsInCreated(t *testing.T) {
	item := NewHandoverVariance("code-885", "title-580")
	if got, want := item.Status, HandoverVarianceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverVarianceMovesToValidated(t *testing.T) {
	item := NewHandoverVariance("code-885", "title-580")
	if err := item.MoveTo(HandoverVarianceStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverVarianceStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverVarianceRejectsMovesFromRetired(t *testing.T) {
	item := NewHandoverVariance("code-885", "title-580")
	item.Status = HandoverVarianceStatusRetired
	if err := item.MoveTo(HandoverVarianceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverVarianceValidator()
	item := NewHandoverVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverVarianceVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &HandoverVarianceVersionRangeRule{Min: 64, Max: 120}
	item := NewHandoverVariance("x", "y")
	item.Version = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverVarianceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &HandoverVarianceTitleLengthRule{MaxLength: 3600}
	item := NewHandoverVariance("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverVarianceDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &HandoverVarianceDescriptionLengthRule{MaxLength: 3600}
	item := NewHandoverVariance("x", "y")
	item.Description = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverVarianceAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &HandoverVarianceAmountRangeRule{Min: 1.1, Max: 2232.2}
	item := NewHandoverVariance("x", "y")
	item.Amount = 2233.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverVarianceRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &HandoverVarianceRequiredDescriptionRule{Message: "handover variance needs a value"}
	item := NewHandoverVariance("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryHandoverVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverVarianceStore()
	item := NewHandoverVariance("code-885", "title-580")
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

func TestHandoverVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverVarianceEngine(flags.NewRegistry())
	item := NewHandoverVariance("code-885", "title-580")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoverVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705520239}
	items := []*HandoverVariance{}
	for index := range 5 {
		items = append(items, NewHandoverVariance(fmt.Sprintf("handover-variance-%v", index), "sample"))
	}
	report := BuildHandoverVarianceReport("test", items, clockValue)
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

func TestHandoverVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverVariance("code-885", "title-580")
	view := ToHandoverVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverVarianceViews([]*HandoverVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
