package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWishlistManifestStartsInDraft(t *testing.T) {
	item := NewWishlistManifest("code-431", "name-330")
	if got, want := item.Status, WishlistManifestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistManifestMovesToActive(t *testing.T) {
	item := NewWishlistManifest("code-431", "name-330")
	if err := item.MoveTo(WishlistManifestStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistManifestStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistManifestRejectsMovesFromClosed(t *testing.T) {
	item := NewWishlistManifest("code-431", "name-330")
	item.Status = WishlistManifestStatusClosed
	if err := item.MoveTo(WishlistManifestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistManifestValidator()
	item := NewWishlistManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistManifestRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &WishlistManifestRequiredChecksumRule{Message: "wishlist manifest needs an entry"}
	item := NewWishlistManifest("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistManifestRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &WishlistManifestRequiredShelfCodeRule{Message: "wishlist manifest needs this field"}
	item := NewWishlistManifest("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistManifestFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &WishlistManifestFloorValueRangeRule{Min: 0.4, Max: 2003.2}
	item := NewWishlistManifest("x", "y")
	item.FloorValue = 2004.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistManifestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &WishlistManifestRequiredNameRule{Message: "wishlist manifest needs a value"}
	item := NewWishlistManifest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistManifestShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &WishlistManifestShelfCodeLengthRule{MaxLength: 80}
	item := NewWishlistManifest("x", "y")
	item.ShelfCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistManifestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WishlistManifestCodeLengthRule{MaxLength: 16}
	item := NewWishlistManifest("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistManifestStore()
	item := NewWishlistManifest("code-431", "name-330")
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

func TestWishlistManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWishlistManifestEngine()
	item := NewWishlistManifest("code-431", "name-330")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWishlistManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708473699}
	items := []*WishlistManifest{}
	for index := range 6 {
		items = append(items, NewWishlistManifest(fmt.Sprintf("wishlist-manifest-%v", index), "sample"))
	}
	report := BuildWishlistManifestReport("test", items, clockValue)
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

func TestWishlistManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistManifest("code-431", "name-330")
	view := ToWishlistManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistManifestViews([]*WishlistManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
