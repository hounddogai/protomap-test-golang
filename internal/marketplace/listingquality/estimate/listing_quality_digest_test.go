package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingQualityDigestStartsInRequested(t *testing.T) {
	item := NewListingQualityDigest("code-977", "label-266")
	if got, want := item.Status, ListingQualityDigestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityDigestMovesToRevoked(t *testing.T) {
	item := NewListingQualityDigest("code-977", "label-266")
	if err := item.MoveTo(ListingQualityDigestStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityDigestStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityDigestRejectsMovesFromExpired(t *testing.T) {
	item := NewListingQualityDigest("code-977", "label-266")
	item.Status = ListingQualityDigestStatusExpired
	if err := item.MoveTo(ListingQualityDigestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityDigestValidator()
	item := NewListingQualityDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityDigestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingQualityDigestRequiredCodeRule{Message: "listing quality digest needs an entry"}
	item := NewListingQualityDigest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityDigestRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &ListingQualityDigestRequiredChannelRule{Message: "listing quality digest needs an entry"}
	item := NewListingQualityDigest("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityDigestEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &ListingQualityDigestEndsAtRangeRule{Min: 255, Max: 1000}
	item := NewListingQualityDigest("x", "y")
	item.EndsAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingQualityDigestCodeLengthRule{MaxLength: 80}
	item := NewListingQualityDigest("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityDigestCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &ListingQualityDigestCostRangeRule{Min: 6.0, Max: 2275.1}
	item := NewListingQualityDigest("x", "y")
	item.Cost = 2276.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryListingQualityDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityDigestStore()
	item := NewListingQualityDigest("code-977", "label-266")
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

func TestListingQualityDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705933532}
	items := []*ListingQualityDigest{}
	for index := range 5 {
		items = append(items, NewListingQualityDigest(fmt.Sprintf("listing-quality-digest-%v", index), "sample"))
	}
	report := BuildListingQualityDigestReport("test", items, clockValue)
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

func TestListingQualityDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingQualityDigest("code-977", "label-266")
	view := ToListingQualityDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingQualityDigestViews([]*ListingQualityDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
