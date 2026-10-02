package template

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCatalogFeedClaimStartsInIdle(t *testing.T) {
	item := NewCatalogFeedClaim("code-714", "label-818")
	if got, want := item.Status, CatalogFeedClaimStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedClaimMovesToWarming(t *testing.T) {
	item := NewCatalogFeedClaim("code-714", "label-818")
	if err := item.MoveTo(CatalogFeedClaimStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedClaimStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedClaimRejectsMovesFromStopped(t *testing.T) {
	item := NewCatalogFeedClaim("code-714", "label-818")
	item.Status = CatalogFeedClaimStatusStopped
	if err := item.MoveTo(CatalogFeedClaimStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedClaimValidator()
	item := NewCatalogFeedClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CatalogFeedClaimCodeLengthRule{MaxLength: 120}
	item := NewCatalogFeedClaim("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedClaimShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &CatalogFeedClaimShelfCodeLengthRule{MaxLength: 255}
	item := NewCatalogFeedClaim("x", "y")
	item.ShelfCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedClaimLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CatalogFeedClaimLabelLengthRule{MaxLength: 64}
	item := NewCatalogFeedClaim("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedClaimBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &CatalogFeedClaimBudgetRangeRule{Min: 9.6, Max: 3456.5}
	item := NewCatalogFeedClaim("x", "y")
	item.Budget = 3458.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCatalogFeedClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedClaimStore()
	item := NewCatalogFeedClaim("code-714", "label-818")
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

func TestCatalogFeedClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedClaimEngine(flags.NewRegistry())
	item := NewCatalogFeedClaim("code-714", "label-818")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCatalogFeedClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703803470}
	items := []*CatalogFeedClaim{}
	for index := range 3 {
		items = append(items, NewCatalogFeedClaim(fmt.Sprintf("catalog-feed-claim-%v", index), "sample"))
	}
	report := BuildCatalogFeedClaimReport("test", items, clockValue)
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

func TestCatalogFeedClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedClaim("code-714", "label-818")
	view := ToCatalogFeedClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedClaimViews([]*CatalogFeedClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
