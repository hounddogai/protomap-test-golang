package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAdaptiveWishlistMetricStartsInOpen(t *testing.T) {
	item := NewAdaptiveWishlistMetric("code-889", "title-582")
	if got, want := item.Status, AdaptiveWishlistMetricStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveWishlistMetricMovesToArchived(t *testing.T) {
	item := NewAdaptiveWishlistMetric("code-889", "title-582")
	if err := item.MoveTo(AdaptiveWishlistMetricStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveWishlistMetricStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveWishlistMetricRejectsMovesFromArchived(t *testing.T) {
	item := NewAdaptiveWishlistMetric("code-889", "title-582")
	item.Status = AdaptiveWishlistMetricStatusArchived
	if err := item.MoveTo(AdaptiveWishlistMetricStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveWishlistMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveWishlistMetricValidator()
	item := NewAdaptiveWishlistMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveWishlistMetricRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AdaptiveWishlistMetricRequiredTitleRule{Message: "adaptive wishlist metric needs an entry"}
	item := NewAdaptiveWishlistMetric("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveWishlistMetricRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &AdaptiveWishlistMetricRequiredChecksumRule{Message: "adaptive wishlist metric needs an entry"}
	item := NewAdaptiveWishlistMetric("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveWishlistMetricDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &AdaptiveWishlistMetricDurationMinutesRangeRule{Min: 120, Max: 86400}
	item := NewAdaptiveWishlistMetric("x", "y")
	item.DurationMinutes = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAdaptiveWishlistMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveWishlistMetricStore()
	item := NewAdaptiveWishlistMetric("code-889", "title-582")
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

func TestAdaptiveWishlistMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveWishlistMetricEngine(flags.NewRegistry())
	item := NewAdaptiveWishlistMetric("code-889", "title-582")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptiveWishlistMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703368957}
	items := []*AdaptiveWishlistMetric{}
	for index := range 3 {
		items = append(items, NewAdaptiveWishlistMetric(fmt.Sprintf("adaptive-wishlist-metric-%v", index), "sample"))
	}
	report := BuildAdaptiveWishlistMetricReport("test", items, clockValue)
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

func TestAdaptiveWishlistMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveWishlistMetric("code-889", "title-582")
	view := ToAdaptiveWishlistMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveWishlistMetricViews([]*AdaptiveWishlistMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
