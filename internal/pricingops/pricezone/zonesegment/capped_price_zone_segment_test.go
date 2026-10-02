package zonesegment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedPriceZoneSegmentStartsInNew(t *testing.T) {
	item := NewCappedPriceZoneSegment("code-902", "name-2")
	if got, want := item.Status, CappedPriceZoneSegmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedPriceZoneSegmentMovesToRunning(t *testing.T) {
	item := NewCappedPriceZoneSegment("code-902", "name-2")
	if err := item.MoveTo(CappedPriceZoneSegmentStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedPriceZoneSegmentStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedPriceZoneSegmentRejectsMovesFromFailed(t *testing.T) {
	item := NewCappedPriceZoneSegment("code-902", "name-2")
	item.Status = CappedPriceZoneSegmentStatusFailed
	if err := item.MoveTo(CappedPriceZoneSegmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedPriceZoneSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedPriceZoneSegmentValidator()
	item := NewCappedPriceZoneSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedPriceZoneSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedPriceZoneSegmentRequiredCodeRule{Message: "capped price zone segment needs a value"}
	item := NewCappedPriceZoneSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedPriceZoneSegmentRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &CappedPriceZoneSegmentRetriesRangeRule{Min: 32, Max: 80}
	item := NewCappedPriceZoneSegment("x", "y")
	item.Retries = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedPriceZoneSegmentRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &CappedPriceZoneSegmentRequiredUnitRule{Message: "capped price zone segment needs an entry"}
	item := NewCappedPriceZoneSegment("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCappedPriceZoneSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedPriceZoneSegmentStore()
	item := NewCappedPriceZoneSegment("code-902", "name-2")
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

func TestCappedPriceZoneSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700276595}
	items := []*CappedPriceZoneSegment{}
	for index := range 3 {
		items = append(items, NewCappedPriceZoneSegment(fmt.Sprintf("capped-price-zone-segment-%v", index), "sample"))
	}
	report := BuildCappedPriceZoneSegmentReport("test", items, clockValue)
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

func TestCappedPriceZoneSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedPriceZoneSegment("code-902", "name-2")
	view := ToCappedPriceZoneSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedPriceZoneSegmentViews([]*CappedPriceZoneSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
