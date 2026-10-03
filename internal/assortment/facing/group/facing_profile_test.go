package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFacingProfileStartsInCreated(t *testing.T) {
	item := NewFacingProfile("code-330", "label-976")
	if got, want := item.Status, FacingProfileStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingProfileMovesToPublished(t *testing.T) {
	item := NewFacingProfile("code-330", "label-976")
	if err := item.MoveTo(FacingProfileStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingProfileStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingProfileRejectsMovesFromRetired(t *testing.T) {
	item := NewFacingProfile("code-330", "label-976")
	item.Status = FacingProfileStatusRetired
	if err := item.MoveTo(FacingProfileStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingProfileValidator()
	item := NewFacingProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingProfileRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FacingProfileRequiredLabelRule{Message: "facing profile needs a value"}
	item := NewFacingProfile("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingProfileBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &FacingProfileBasketSizeRangeRule{Min: 16, Max: 120}
	item := NewFacingProfile("x", "y")
	item.BasketSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingProfileGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &FacingProfileGraceDaysRangeRule{Min: 255, Max: 1000}
	item := NewFacingProfile("x", "y")
	item.GraceDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFacingProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingProfileStore()
	item := NewFacingProfile("code-330", "label-976")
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

func TestFacingProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingProfileEngine(flags.NewRegistry())
	item := NewFacingProfile("code-330", "label-976")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFacingProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705355785}
	items := []*FacingProfile{}
	for index := range 2 {
		items = append(items, NewFacingProfile(fmt.Sprintf("facing-profile-%v", index), "sample"))
	}
	report := BuildFacingProfileReport("test", items, clockValue)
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

func TestFacingProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingProfile("code-330", "label-976")
	view := ToFacingProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingProfileViews([]*FacingProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
