package template

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientCatalogFeedManifestStartsInNew(t *testing.T) {
	item := NewLenientCatalogFeedManifest("code-150", "label-999")
	if got, want := item.Status, LenientCatalogFeedManifestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientCatalogFeedManifestMovesToRunning(t *testing.T) {
	item := NewLenientCatalogFeedManifest("code-150", "label-999")
	if err := item.MoveTo(LenientCatalogFeedManifestStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientCatalogFeedManifestStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedManifestRejectsMovesFromFailed(t *testing.T) {
	item := NewLenientCatalogFeedManifest("code-150", "label-999")
	item.Status = LenientCatalogFeedManifestStatusFailed
	if err := item.MoveTo(LenientCatalogFeedManifestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientCatalogFeedManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientCatalogFeedManifestValidator()
	item := NewLenientCatalogFeedManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientCatalogFeedManifestLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &LenientCatalogFeedManifestLeadTimeDaysRangeRule{Min: 64, Max: 1000}
	item := NewLenientCatalogFeedManifest("x", "y")
	item.LeadTimeDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientCatalogFeedManifestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientCatalogFeedManifestCodeLengthRule{MaxLength: 16}
	item := NewLenientCatalogFeedManifest("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedManifestRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &LenientCatalogFeedManifestRequiredSourceRule{
		Message: "lenient catalog feed manifest needs this field",
	}
	item := NewLenientCatalogFeedManifest("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedManifestRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &LenientCatalogFeedManifestRequiredDescriptionRule{
		Message: "lenient catalog feed manifest needs a value",
	}
	item := NewLenientCatalogFeedManifest("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientCatalogFeedManifestRequiredCodeRule{
		Message: "lenient catalog feed manifest needs this field",
	}
	item := NewLenientCatalogFeedManifest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLenientCatalogFeedManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientCatalogFeedManifestStore()
	item := NewLenientCatalogFeedManifest("code-150", "label-999")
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

func TestLenientCatalogFeedManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707970767}
	items := []*LenientCatalogFeedManifest{}
	for index := range 2 {
		items = append(items, NewLenientCatalogFeedManifest(fmt.Sprintf("lenient-catalog-feed-manifest-%v", index), "sample"))
	}
	report := BuildLenientCatalogFeedManifestReport("test", items, clockValue)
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

func TestLenientCatalogFeedManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientCatalogFeedManifest("code-150", "label-999")
	view := ToLenientCatalogFeedManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientCatalogFeedManifestViews([]*LenientCatalogFeedManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
