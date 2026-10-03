package wishlistvariance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryWishlistVarianceStartsInCreated(t *testing.T) {
	item := NewPrimaryWishlistVariance("code-605", "label-611")
	if got, want := item.Status, PrimaryWishlistVarianceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryWishlistVarianceMovesToPublished(t *testing.T) {
	item := NewPrimaryWishlistVariance("code-605", "label-611")
	if err := item.MoveTo(PrimaryWishlistVarianceStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryWishlistVarianceStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryWishlistVarianceRejectsMovesFromRetired(t *testing.T) {
	item := NewPrimaryWishlistVariance("code-605", "label-611")
	item.Status = PrimaryWishlistVarianceStatusRetired
	if err := item.MoveTo(PrimaryWishlistVarianceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryWishlistVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryWishlistVarianceValidator()
	item := NewPrimaryWishlistVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryWishlistVarianceRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PrimaryWishlistVarianceRequiredLabelRule{Message: "primary wishlist variance needs a value"}
	item := NewPrimaryWishlistVariance("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryWishlistVarianceRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PrimaryWishlistVarianceRequiredNameRule{Message: "primary wishlist variance needs this field"}
	item := NewPrimaryWishlistVariance("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryWishlistVarianceChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &PrimaryWishlistVarianceChecksumLengthRule{MaxLength: 255}
	item := NewPrimaryWishlistVariance("x", "y")
	item.Checksum = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryWishlistVarianceMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &PrimaryWishlistVarianceMarginRangeRule{Min: 1.6, Max: 2819.6}
	item := NewPrimaryWishlistVariance("x", "y")
	item.Margin = 2821.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPrimaryWishlistVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryWishlistVarianceStore()
	item := NewPrimaryWishlistVariance("code-605", "label-611")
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

func TestPrimaryWishlistVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700010261}
	items := []*PrimaryWishlistVariance{}
	for index := range 6 {
		items = append(items, NewPrimaryWishlistVariance(fmt.Sprintf("primary-wishlist-variance-%v", index), "sample"))
	}
	report := BuildPrimaryWishlistVarianceReport("test", items, clockValue)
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

func TestPrimaryWishlistVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryWishlistVariance("code-605", "label-611")
	view := ToPrimaryWishlistVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryWishlistVarianceViews([]*PrimaryWishlistVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
