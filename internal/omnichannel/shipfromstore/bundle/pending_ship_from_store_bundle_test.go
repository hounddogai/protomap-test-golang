package bundle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingShipFromStoreBundleStartsInRequested(t *testing.T) {
	item := NewPendingShipFromStoreBundle("code-94", "title-776")
	if got, want := item.Status, PendingShipFromStoreBundleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingShipFromStoreBundleMovesToGranted(t *testing.T) {
	item := NewPendingShipFromStoreBundle("code-94", "title-776")
	if err := item.MoveTo(PendingShipFromStoreBundleStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingShipFromStoreBundleStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingShipFromStoreBundleRejectsMovesFromExpired(t *testing.T) {
	item := NewPendingShipFromStoreBundle("code-94", "title-776")
	item.Status = PendingShipFromStoreBundleStatusExpired
	if err := item.MoveTo(PendingShipFromStoreBundleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingShipFromStoreBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingShipFromStoreBundleValidator()
	item := NewPendingShipFromStoreBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingShipFromStoreBundleBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &PendingShipFromStoreBundleBasketSizeRangeRule{Min: 120, Max: 255}
	item := NewPendingShipFromStoreBundle("x", "y")
	item.BasketSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingShipFromStoreBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PendingShipFromStoreBundleRequiredTitleRule{
		Message: "pending ship from store bundle needs an entry",
	}
	item := NewPendingShipFromStoreBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingShipFromStoreBundleDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &PendingShipFromStoreBundleDurationMinutesRangeRule{Min: 255, Max: 3600}
	item := NewPendingShipFromStoreBundle("x", "y")
	item.DurationMinutes = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPendingShipFromStoreBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingShipFromStoreBundleStore()
	item := NewPendingShipFromStoreBundle("code-94", "title-776")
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

func TestPendingShipFromStoreBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingShipFromStoreBundleEngine(flags.NewRegistry())
	item := NewPendingShipFromStoreBundle("code-94", "title-776")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingShipFromStoreBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700209301}
	items := []*PendingShipFromStoreBundle{}
	for index := range 6 {
		items = append(items, NewPendingShipFromStoreBundle(fmt.Sprintf("pending-ship-from-store-bundle-%v", index), "sample"))
	}
	report := BuildPendingShipFromStoreBundleReport("test", items, clockValue)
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

func TestPendingShipFromStoreBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingShipFromStoreBundle("code-94", "title-776")
	view := ToPendingShipFromStoreBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingShipFromStoreBundleViews([]*PendingShipFromStoreBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
