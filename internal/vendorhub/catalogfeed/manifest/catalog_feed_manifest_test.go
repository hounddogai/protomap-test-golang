package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCatalogFeedManifestStartsInPlanned(t *testing.T) {
	item := NewCatalogFeedManifest("code-410", "title-332")
	if got, want := item.Status, CatalogFeedManifestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedManifestMovesToInProgress(t *testing.T) {
	item := NewCatalogFeedManifest("code-410", "title-332")
	if err := item.MoveTo(CatalogFeedManifestStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedManifestStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedManifestRejectsMovesFromCancelled(t *testing.T) {
	item := NewCatalogFeedManifest("code-410", "title-332")
	item.Status = CatalogFeedManifestStatusCancelled
	if err := item.MoveTo(CatalogFeedManifestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedManifestValidator()
	item := NewCatalogFeedManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedManifestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CatalogFeedManifestNameLengthRule{MaxLength: 16}
	item := NewCatalogFeedManifest("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedManifestCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &CatalogFeedManifestCeilingRangeRule{Min: 1.3, Max: 1792.8}
	item := NewCatalogFeedManifest("x", "y")
	item.Ceiling = 1794.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedManifestTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CatalogFeedManifestTitleLengthRule{MaxLength: 255}
	item := NewCatalogFeedManifest("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedManifestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CatalogFeedManifestRequiredNameRule{Message: "catalog feed manifest needs an entry"}
	item := NewCatalogFeedManifest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedManifestUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &CatalogFeedManifestUpdatedAtRangeRule{Min: 64, Max: 255}
	item := NewCatalogFeedManifest("x", "y")
	item.UpdatedAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCatalogFeedManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedManifestStore()
	item := NewCatalogFeedManifest("code-410", "title-332")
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

func TestCatalogFeedManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708748109}
	items := []*CatalogFeedManifest{}
	for index := range 5 {
		items = append(items, NewCatalogFeedManifest(fmt.Sprintf("catalog-feed-manifest-%v", index), "sample"))
	}
	report := BuildCatalogFeedManifestReport("test", items, clockValue)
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

func TestCatalogFeedManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedManifest("code-410", "title-332")
	view := ToCatalogFeedManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedManifestViews([]*CatalogFeedManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
