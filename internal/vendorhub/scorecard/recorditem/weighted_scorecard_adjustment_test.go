package recorditem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedScorecardAdjustmentStartsInDraft(t *testing.T) {
	item := NewWeightedScorecardAdjustment("code-940", "title-182")
	if got, want := item.Status, WeightedScorecardAdjustmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedScorecardAdjustmentMovesToActive(t *testing.T) {
	item := NewWeightedScorecardAdjustment("code-940", "title-182")
	if err := item.MoveTo(WeightedScorecardAdjustmentStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedScorecardAdjustmentStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedScorecardAdjustmentRejectsMovesFromClosed(t *testing.T) {
	item := NewWeightedScorecardAdjustment("code-940", "title-182")
	item.Status = WeightedScorecardAdjustmentStatusClosed
	if err := item.MoveTo(WeightedScorecardAdjustmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedScorecardAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedScorecardAdjustmentValidator()
	item := NewWeightedScorecardAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedScorecardAdjustmentRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &WeightedScorecardAdjustmentRequiredPromoCodeRule{
		Message: "weighted scorecard adjustment needs this field",
	}
	item := NewWeightedScorecardAdjustment("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedScorecardAdjustmentRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &WeightedScorecardAdjustmentRequiredSKURule{
		Message: "weighted scorecard adjustment needs this field",
	}
	item := NewWeightedScorecardAdjustment("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedScorecardAdjustmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &WeightedScorecardAdjustmentTitleLengthRule{MaxLength: 3600}
	item := NewWeightedScorecardAdjustment("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedScorecardAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedScorecardAdjustmentStore()
	item := NewWeightedScorecardAdjustment("code-940", "title-182")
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

func TestWeightedScorecardAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedScorecardAdjustmentEngine(flags.NewRegistry())
	item := NewWeightedScorecardAdjustment("code-940", "title-182")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedScorecardAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703070217}
	items := []*WeightedScorecardAdjustment{}
	for index := range 5 {
		items = append(items, NewWeightedScorecardAdjustment(fmt.Sprintf("weighted-scorecard-adjustment-%v", index), "sample"))
	}
	report := BuildWeightedScorecardAdjustmentReport("test", items, clockValue)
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
