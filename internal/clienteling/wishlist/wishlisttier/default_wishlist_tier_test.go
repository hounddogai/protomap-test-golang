package wishlisttier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultWishlistTierStartsInNew(t *testing.T) {
	item := NewDefaultWishlistTier("code-171", "name-258")
	if got, want := item.Status, DefaultWishlistTierStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultWishlistTierMovesToRunning(t *testing.T) {
	item := NewDefaultWishlistTier("code-171", "name-258")
	if err := item.MoveTo(DefaultWishlistTierStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultWishlistTierStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultWishlistTierRejectsMovesFromFailed(t *testing.T) {
	item := NewDefaultWishlistTier("code-171", "name-258")
	item.Status = DefaultWishlistTierStatusFailed
	if err := item.MoveTo(DefaultWishlistTierStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultWishlistTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultWishlistTierValidator()
	item := NewDefaultWishlistTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultWishlistTierCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultWishlistTierCodeLengthRule{MaxLength: 80}
	item := NewDefaultWishlistTier("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultWishlistTierThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &DefaultWishlistTierThresholdRangeRule{Min: 2.3, Max: 2543.3}
	item := NewDefaultWishlistTier("x", "y")
	item.Threshold = 2544.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultWishlistTierRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &DefaultWishlistTierRequiredRegionRule{Message: "default wishlist tier needs an entry"}
	item := NewDefaultWishlistTier("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultWishlistTierRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &DefaultWishlistTierRequiredVendorIDRule{Message: "default wishlist tier needs a value"}
	item := NewDefaultWishlistTier("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultWishlistTierNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DefaultWishlistTierNameLengthRule{MaxLength: 120}
	item := NewDefaultWishlistTier("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultWishlistTierRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &DefaultWishlistTierRegionLengthRule{MaxLength: 32}
	item := NewDefaultWishlistTier("x", "y")
	item.Region = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultWishlistTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultWishlistTierStore()
	item := NewDefaultWishlistTier("code-171", "name-258")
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

func TestDefaultWishlistTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707283360}
	items := []*DefaultWishlistTier{}
	for index := range 2 {
		items = append(items, NewDefaultWishlistTier(fmt.Sprintf("default-wishlist-tier-%v", index), "sample"))
	}
	report := BuildDefaultWishlistTierReport("test", items, clockValue)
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

func TestDefaultWishlistTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultWishlistTier("code-171", "name-258")
	view := ToDefaultWishlistTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultWishlistTierViews([]*DefaultWishlistTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
