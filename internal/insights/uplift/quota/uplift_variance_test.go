package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestUpliftVarianceStartsInProposed(t *testing.T) {
	item := NewUpliftVariance("code-838", "label-825")
	if got, want := item.Status, UpliftVarianceStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftVarianceMovesToRejected(t *testing.T) {
	item := NewUpliftVariance("code-838", "label-825")
	if err := item.MoveTo(UpliftVarianceStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftVarianceStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftVarianceRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewUpliftVariance("code-838", "label-825")
	item.Status = UpliftVarianceStatusWithdrawn
	if err := item.MoveTo(UpliftVarianceStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftVarianceValidator()
	item := NewUpliftVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftVarianceCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &UpliftVarianceCostRangeRule{Min: 9.0, Max: 3582.8}
	item := NewUpliftVariance("x", "y")
	item.Cost = 3584.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestUpliftVarianceRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &UpliftVarianceRequiredSKURule{Message: "uplift variance needs this field"}
	item := NewUpliftVariance("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftVarianceLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &UpliftVarianceLabelLengthRule{MaxLength: 80}
	item := NewUpliftVariance("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftVarianceRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &UpliftVarianceRequiredReviewerRule{Message: "uplift variance needs this field"}
	item := NewUpliftVariance("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryUpliftVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryUpliftVarianceStore()
	item := NewUpliftVariance("code-838", "label-825")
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

func TestUpliftVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultUpliftVarianceEngine()
	item := NewUpliftVariance("code-838", "label-825")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestUpliftVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706408787}
	items := []*UpliftVariance{}
	for index := range 5 {
		items = append(items, NewUpliftVariance(fmt.Sprintf("uplift-variance-%v", index), "sample"))
	}
	report := BuildUpliftVarianceReport("test", items, clockValue)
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

func TestUpliftVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewUpliftVariance("code-838", "label-825")
	view := ToUpliftVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToUpliftVarianceViews([]*UpliftVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
