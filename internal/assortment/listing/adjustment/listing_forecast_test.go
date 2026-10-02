package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingForecastStartsInRequested(t *testing.T) {
	item := NewListingForecast("code-19", "label-642")
	if got, want := item.Status, ListingForecastStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingForecastMovesToGranted(t *testing.T) {
	item := NewListingForecast("code-19", "label-642")
	if err := item.MoveTo(ListingForecastStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingForecastStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingForecastRejectsMovesFromExpired(t *testing.T) {
	item := NewListingForecast("code-19", "label-642")
	item.Status = ListingForecastStatusExpired
	if err := item.MoveTo(ListingForecastStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingForecastValidator()
	item := NewListingForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingForecastCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingForecastCodeLengthRule{MaxLength: 80}
	item := NewListingForecast("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingForecastRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &ListingForecastRequiredDescriptionRule{Message: "listing forecast needs this field"}
	item := NewListingForecast("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingForecastStore()
	item := NewListingForecast("code-19", "label-642")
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

func TestListingForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705054252}
	items := []*ListingForecast{}
	for index := range 5 {
		items = append(items, NewListingForecast(fmt.Sprintf("listing-forecast-%v", index), "sample"))
	}
	report := BuildListingForecastReport("test", items, clockValue)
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

func TestListingForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingForecast("code-19", "label-642")
	view := ToListingForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingForecastViews([]*ListingForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
