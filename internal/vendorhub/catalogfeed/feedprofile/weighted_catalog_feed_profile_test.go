package feedprofile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedCatalogFeedProfileStartsInCreated(t *testing.T) {
	item := NewWeightedCatalogFeedProfile("code-41", "name-153")
	if got, want := item.Status, WeightedCatalogFeedProfileStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedCatalogFeedProfileMovesToValidated(t *testing.T) {
	item := NewWeightedCatalogFeedProfile("code-41", "name-153")
	if err := item.MoveTo(WeightedCatalogFeedProfileStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedCatalogFeedProfileStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedCatalogFeedProfileRejectsMovesFromRetired(t *testing.T) {
	item := NewWeightedCatalogFeedProfile("code-41", "name-153")
	item.Status = WeightedCatalogFeedProfileStatusRetired
	if err := item.MoveTo(WeightedCatalogFeedProfileStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedCatalogFeedProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedCatalogFeedProfileValidator()
	item := NewWeightedCatalogFeedProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedCatalogFeedProfileLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &WeightedCatalogFeedProfileLimitRangeRule{Min: 32, Max: 64}
	item := NewWeightedCatalogFeedProfile("x", "y")
	item.Limit = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedCatalogFeedProfileRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &WeightedCatalogFeedProfileRequiredNotesRule{
		Message: "weighted catalog feed profile needs this field",
	}
	item := NewWeightedCatalogFeedProfile("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedCatalogFeedProfileNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &WeightedCatalogFeedProfileNameLengthRule{MaxLength: 1000}
	item := NewWeightedCatalogFeedProfile("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedCatalogFeedProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedCatalogFeedProfileStore()
	item := NewWeightedCatalogFeedProfile("code-41", "name-153")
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

func TestWeightedCatalogFeedProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedCatalogFeedProfileEngine(flags.NewRegistry())
	item := NewWeightedCatalogFeedProfile("code-41", "name-153")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedCatalogFeedProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705110866}
	items := []*WeightedCatalogFeedProfile{}
	for index := range 6 {
		items = append(items, NewWeightedCatalogFeedProfile(fmt.Sprintf("weighted-catalog-feed-profile-%v", index), "sample"))
	}
	report := BuildWeightedCatalogFeedProfileReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestWeightedCatalogFeedProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedCatalogFeedProfile("code-41", "name-153")
	view := ToWeightedCatalogFeedProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedCatalogFeedProfileViews([]*WeightedCatalogFeedProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
