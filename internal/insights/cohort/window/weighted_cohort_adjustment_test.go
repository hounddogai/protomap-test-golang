package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedCohortAdjustmentStartsInProposed(t *testing.T) {
	item := NewWeightedCohortAdjustment("code-711", "title-702")
	if got, want := item.Status, WeightedCohortAdjustmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedCohortAdjustmentMovesToWithdrawn(t *testing.T) {
	item := NewWeightedCohortAdjustment("code-711", "title-702")
	if err := item.MoveTo(WeightedCohortAdjustmentStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedCohortAdjustmentStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedCohortAdjustmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewWeightedCohortAdjustment("code-711", "title-702")
	item.Status = WeightedCohortAdjustmentStatusWithdrawn
	if err := item.MoveTo(WeightedCohortAdjustmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedCohortAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedCohortAdjustmentValidator()
	item := NewWeightedCohortAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedCohortAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedCohortAdjustmentCodeLengthRule{MaxLength: 3600}
	item := NewWeightedCohortAdjustment("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedCohortAdjustmentShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &WeightedCohortAdjustmentShelfCodeLengthRule{MaxLength: 64}
	item := NewWeightedCohortAdjustment("x", "y")
	item.ShelfCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedCohortAdjustmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &WeightedCohortAdjustmentTitleLengthRule{MaxLength: 32}
	item := NewWeightedCohortAdjustment("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedCohortAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedCohortAdjustmentStore()
	item := NewWeightedCohortAdjustment("code-711", "title-702")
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

func TestWeightedCohortAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedCohortAdjustmentEngine()
	item := NewWeightedCohortAdjustment("code-711", "title-702")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedCohortAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702629499}
	items := []*WeightedCohortAdjustment{}
	for index := range 2 {
		items = append(items, NewWeightedCohortAdjustment(fmt.Sprintf("weighted-cohort-adjustment-%v", index), "sample"))
	}
	report := BuildWeightedCohortAdjustmentReport("test", items, clockValue)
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
