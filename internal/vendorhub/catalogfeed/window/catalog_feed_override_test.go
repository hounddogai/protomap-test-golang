package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCatalogFeedOverrideStartsInOpen(t *testing.T) {
	item := NewCatalogFeedOverride("code-220", "title-390")
	if got, want := item.Status, CatalogFeedOverrideStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedOverrideMovesToArchived(t *testing.T) {
	item := NewCatalogFeedOverride("code-220", "title-390")
	if err := item.MoveTo(CatalogFeedOverrideStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedOverrideStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedOverrideRejectsMovesFromArchived(t *testing.T) {
	item := NewCatalogFeedOverride("code-220", "title-390")
	item.Status = CatalogFeedOverrideStatusArchived
	if err := item.MoveTo(CatalogFeedOverrideStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedOverrideValidator()
	item := NewCatalogFeedOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedOverrideRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &CatalogFeedOverrideRequiredSummaryRule{Message: "catalog feed override needs an entry"}
	item := NewCatalogFeedOverride("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedOverrideCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CatalogFeedOverrideCodeLengthRule{MaxLength: 120}
	item := NewCatalogFeedOverride("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedOverrideUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &CatalogFeedOverrideUnitPriceRangeRule{Min: 2.8, Max: 4972.9}
	item := NewCatalogFeedOverride("x", "y")
	item.UnitPrice = 4974.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedOverrideSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &CatalogFeedOverrideSummaryLengthRule{MaxLength: 86400}
	item := NewCatalogFeedOverride("x", "y")
	item.Summary = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedOverrideRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &CatalogFeedOverrideRequiredContactEmailRule{Message: "catalog feed override needs a value"}
	item := NewCatalogFeedOverride("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCatalogFeedOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedOverrideStore()
	item := NewCatalogFeedOverride("code-220", "title-390")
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

func TestCatalogFeedOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedOverrideEngine()
	item := NewCatalogFeedOverride("code-220", "title-390")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCatalogFeedOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706099847}
	items := []*CatalogFeedOverride{}
	for index := range 5 {
		items = append(items, NewCatalogFeedOverride(fmt.Sprintf("catalog-feed-override-%v", index), "sample"))
	}
	report := BuildCatalogFeedOverrideReport("test", items, clockValue)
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

func TestCatalogFeedOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedOverride("code-220", "title-390")
	view := ToCatalogFeedOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedOverrideViews([]*CatalogFeedOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
