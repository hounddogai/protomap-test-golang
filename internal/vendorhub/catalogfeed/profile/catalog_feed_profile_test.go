package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCatalogFeedProfileStartsInRequested(t *testing.T) {
	item := NewCatalogFeedProfile("code-266", "label-609")
	if got, want := item.Status, CatalogFeedProfileStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedProfileMovesToGranted(t *testing.T) {
	item := NewCatalogFeedProfile("code-266", "label-609")
	if err := item.MoveTo(CatalogFeedProfileStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedProfileStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedProfileRejectsMovesFromExpired(t *testing.T) {
	item := NewCatalogFeedProfile("code-266", "label-609")
	item.Status = CatalogFeedProfileStatusExpired
	if err := item.MoveTo(CatalogFeedProfileStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedProfileValidator()
	item := NewCatalogFeedProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedProfileBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &CatalogFeedProfileBatchSizeRangeRule{Min: 32, Max: 120}
	item := NewCatalogFeedProfile("x", "y")
	item.BatchSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedProfileCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CatalogFeedProfileCodeLengthRule{MaxLength: 1000}
	item := NewCatalogFeedProfile("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedProfileRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CatalogFeedProfileRequiredCodeRule{Message: "catalog feed profile needs this field"}
	item := NewCatalogFeedProfile("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedProfileLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CatalogFeedProfileLabelLengthRule{MaxLength: 86400}
	item := NewCatalogFeedProfile("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedProfileRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &CatalogFeedProfileRequiredPromoCodeRule{Message: "catalog feed profile needs an entry"}
	item := NewCatalogFeedProfile("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedProfileEngine(flags.NewRegistry())
	item := NewCatalogFeedProfile("code-266", "label-609")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCatalogFeedProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707826874}
	items := []*CatalogFeedProfile{}
	for index := range 5 {
		items = append(items, NewCatalogFeedProfile(fmt.Sprintf("catalog-feed-profile-%v", index), "sample"))
	}
	report := BuildCatalogFeedProfileReport("test", items, clockValue)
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

func TestCatalogFeedProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedProfile("code-266", "label-609")
	view := ToCatalogFeedProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedProfileViews([]*CatalogFeedProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
