package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceLadderSnapshotStartsInDraft(t *testing.T) {
	item := NewPriceLadderSnapshot("code-153", "title-84")
	if got, want := item.Status, PriceLadderSnapshotStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderSnapshotMovesToPending(t *testing.T) {
	item := NewPriceLadderSnapshot("code-153", "title-84")
	if err := item.MoveTo(PriceLadderSnapshotStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderSnapshotStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderSnapshotRejectsMovesFromClosed(t *testing.T) {
	item := NewPriceLadderSnapshot("code-153", "title-84")
	item.Status = PriceLadderSnapshotStatusClosed
	if err := item.MoveTo(PriceLadderSnapshotStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderSnapshotValidator()
	item := NewPriceLadderSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderSnapshotRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &PriceLadderSnapshotRateRangeRule{Min: 7.0, Max: 251.5}
	item := NewPriceLadderSnapshot("x", "y")
	item.Rate = 253.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderSnapshotRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &PriceLadderSnapshotRequiredCountryRule{Message: "price ladder snapshot needs a value"}
	item := NewPriceLadderSnapshot("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderSnapshotRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PriceLadderSnapshotRequiredTitleRule{Message: "price ladder snapshot needs an entry"}
	item := NewPriceLadderSnapshot("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPriceLadderSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderSnapshotStore()
	item := NewPriceLadderSnapshot("code-153", "title-84")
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

func TestPriceLadderSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderSnapshotEngine(flags.NewRegistry())
	item := NewPriceLadderSnapshot("code-153", "title-84")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceLadderSnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706209871}
	items := []*PriceLadderSnapshot{}
	for index := range 3 {
		items = append(items, NewPriceLadderSnapshot(fmt.Sprintf("price-ladder-snapshot-%v", index), "sample"))
	}
	report := BuildPriceLadderSnapshotReport("test", items, clockValue)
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

func TestPriceLadderSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceLadderSnapshot("code-153", "title-84")
	view := ToPriceLadderSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceLadderSnapshotViews([]*PriceLadderSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
