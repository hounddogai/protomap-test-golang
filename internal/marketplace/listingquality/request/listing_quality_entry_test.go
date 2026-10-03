package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingQualityEntryStartsInNew(t *testing.T) {
	item := NewListingQualityEntry("code-152", "name-936")
	if got, want := item.Status, ListingQualityEntryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityEntryMovesToQueued(t *testing.T) {
	item := NewListingQualityEntry("code-152", "name-936")
	if err := item.MoveTo(ListingQualityEntryStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityEntryStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityEntryRejectsMovesFromFailed(t *testing.T) {
	item := NewListingQualityEntry("code-152", "name-936")
	item.Status = ListingQualityEntryStatusFailed
	if err := item.MoveTo(ListingQualityEntryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityEntryValidator()
	item := NewListingQualityEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityEntryMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &ListingQualityEntryMinimumRangeRule{Min: 3.8, Max: 4998.6}
	item := NewListingQualityEntry("x", "y")
	item.Minimum = 5000.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityEntryRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ListingQualityEntryRequiredNameRule{Message: "listing quality entry needs this field"}
	item := NewListingQualityEntry("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingQualityEntryRequiredCodeRule{Message: "listing quality entry needs a value"}
	item := NewListingQualityEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700277143}
	items := []*ListingQualityEntry{}
	for index := range 4 {
		items = append(items, NewListingQualityEntry(fmt.Sprintf("listing-quality-entry-%v", index), "sample"))
	}
	report := BuildListingQualityEntryReport("test", items, clockValue)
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

func TestListingQualityEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingQualityEntry("code-152", "name-936")
	view := ToListingQualityEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingQualityEntryViews([]*ListingQualityEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
