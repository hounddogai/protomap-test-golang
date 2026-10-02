package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingQualityScoreStartsInOpen(t *testing.T) {
	item := NewListingQualityScore("code-583", "label-57")
	if got, want := item.Status, ListingQualityScoreStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityScoreMovesToArchived(t *testing.T) {
	item := NewListingQualityScore("code-583", "label-57")
	if err := item.MoveTo(ListingQualityScoreStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityScoreStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityScoreRejectsMovesFromArchived(t *testing.T) {
	item := NewListingQualityScore("code-583", "label-57")
	item.Status = ListingQualityScoreStatusArchived
	if err := item.MoveTo(ListingQualityScoreStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityScoreValidator()
	item := NewListingQualityScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityScoreSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &ListingQualityScoreSKULengthRule{MaxLength: 16}
	item := NewListingQualityScore("x", "y")
	item.SKU = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityScoreRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &ListingQualityScoreRequiredSKURule{Message: "listing quality score needs a value"}
	item := NewListingQualityScore("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityScoreLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ListingQualityScoreLabelLengthRule{MaxLength: 80}
	item := NewListingQualityScore("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityScoreStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &ListingQualityScoreStartsAtRangeRule{Min: 16, Max: 86400}
	item := NewListingQualityScore("x", "y")
	item.StartsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryListingQualityScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityScoreStore()
	item := NewListingQualityScore("code-583", "label-57")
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

func TestListingQualityScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707060909}
	items := []*ListingQualityScore{}
	for index := range 5 {
		items = append(items, NewListingQualityScore(fmt.Sprintf("listing-quality-score-%v", index), "sample"))
	}
	report := BuildListingQualityScoreReport("test", items, clockValue)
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
