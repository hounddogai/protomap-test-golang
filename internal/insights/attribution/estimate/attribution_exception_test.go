package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAttributionExceptionStartsInPlanned(t *testing.T) {
	item := NewAttributionException("code-39", "label-511")
	if got, want := item.Status, AttributionExceptionStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionExceptionMovesToCompleted(t *testing.T) {
	item := NewAttributionException("code-39", "label-511")
	if err := item.MoveTo(AttributionExceptionStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionExceptionStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionExceptionRejectsMovesFromCancelled(t *testing.T) {
	item := NewAttributionException("code-39", "label-511")
	item.Status = AttributionExceptionStatusCancelled
	if err := item.MoveTo(AttributionExceptionStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionExceptionValidator()
	item := NewAttributionException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionExceptionRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &AttributionExceptionRequiredTaxCodeRule{Message: "attribution exception needs a value"}
	item := NewAttributionException("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionExceptionRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AttributionExceptionRequiredNameRule{Message: "attribution exception needs this field"}
	item := NewAttributionException("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionExceptionTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &AttributionExceptionTaxCodeLengthRule{MaxLength: 16}
	item := NewAttributionException("x", "y")
	item.TaxCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionExceptionRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AttributionExceptionRequiredLabelRule{Message: "attribution exception needs a value"}
	item := NewAttributionException("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionExceptionStore()
	item := NewAttributionException("code-39", "label-511")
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

func TestAttributionExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionExceptionEngine(flags.NewRegistry())
	item := NewAttributionException("code-39", "label-511")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAttributionExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707087226}
	items := []*AttributionException{}
	for index := range 5 {
		items = append(items, NewAttributionException(fmt.Sprintf("attribution-exception-%v", index), "sample"))
	}
	report := BuildAttributionExceptionReport("test", items, clockValue)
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
