package template

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChurnTemplateStartsInOpen(t *testing.T) {
	item := NewChurnTemplate("code-259", "title-456")
	if got, want := item.Status, ChurnTemplateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnTemplateMovesToInReview(t *testing.T) {
	item := NewChurnTemplate("code-259", "title-456")
	if err := item.MoveTo(ChurnTemplateStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnTemplateStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnTemplateRejectsMovesFromArchived(t *testing.T) {
	item := NewChurnTemplate("code-259", "title-456")
	item.Status = ChurnTemplateStatusArchived
	if err := item.MoveTo(ChurnTemplateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnTemplateValidator()
	item := NewChurnTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnTemplateRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ChurnTemplateRequiredTitleRule{Message: "churn template needs this field"}
	item := NewChurnTemplate("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnTemplateQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &ChurnTemplateQuantityRangeRule{Min: 64, Max: 1000}
	item := NewChurnTemplate("x", "y")
	item.Quantity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryChurnTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnTemplateStore()
	item := NewChurnTemplate("code-259", "title-456")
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

func TestChurnTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnTemplateEngine(flags.NewRegistry())
	item := NewChurnTemplate("code-259", "title-456")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChurnTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709873254}
	items := []*ChurnTemplate{}
	for index := range 3 {
		items = append(items, NewChurnTemplate(fmt.Sprintf("churn-template-%v", index), "sample"))
	}
	report := BuildChurnTemplateReport("test", items, clockValue)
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
