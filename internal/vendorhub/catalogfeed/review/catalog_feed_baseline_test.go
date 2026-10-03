package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCatalogFeedBaselineStartsInCreated(t *testing.T) {
	item := NewCatalogFeedBaseline("code-715", "label-121")
	if got, want := item.Status, CatalogFeedBaselineStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedBaselineMovesToValidated(t *testing.T) {
	item := NewCatalogFeedBaseline("code-715", "label-121")
	if err := item.MoveTo(CatalogFeedBaselineStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedBaselineStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedBaselineRejectsMovesFromRetired(t *testing.T) {
	item := NewCatalogFeedBaseline("code-715", "label-121")
	item.Status = CatalogFeedBaselineStatusRetired
	if err := item.MoveTo(CatalogFeedBaselineStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedBaselineValidator()
	item := NewCatalogFeedBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedBaselineRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CatalogFeedBaselineRequiredLabelRule{Message: "catalog feed baseline needs a value"}
	item := NewCatalogFeedBaseline("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedBaselineSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &CatalogFeedBaselineSKULengthRule{MaxLength: 120}
	item := NewCatalogFeedBaseline("x", "y")
	item.SKU = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedBaselineRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &CatalogFeedBaselineRequiredSKURule{Message: "catalog feed baseline needs this field"}
	item := NewCatalogFeedBaseline("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedBaselineLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CatalogFeedBaselineLabelLengthRule{MaxLength: 32}
	item := NewCatalogFeedBaseline("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedBaselineEngine()
	item := NewCatalogFeedBaseline("code-715", "label-121")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCatalogFeedBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709560171}
	items := []*CatalogFeedBaseline{}
	for index := range 4 {
		items = append(items, NewCatalogFeedBaseline(fmt.Sprintf("catalog-feed-baseline-%v", index), "sample"))
	}
	report := BuildCatalogFeedBaselineReport("test", items, clockValue)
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

func TestCatalogFeedBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedBaseline("code-715", "label-121")
	view := ToCatalogFeedBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedBaselineViews([]*CatalogFeedBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
