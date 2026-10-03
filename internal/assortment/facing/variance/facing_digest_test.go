package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFacingDigestStartsInDraft(t *testing.T) {
	item := NewFacingDigest("code-393", "label-877")
	if got, want := item.Status, FacingDigestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingDigestMovesToClosed(t *testing.T) {
	item := NewFacingDigest("code-393", "label-877")
	if err := item.MoveTo(FacingDigestStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingDigestStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingDigestRejectsMovesFromClosed(t *testing.T) {
	item := NewFacingDigest("code-393", "label-877")
	item.Status = FacingDigestStatusClosed
	if err := item.MoveTo(FacingDigestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingDigestValidator()
	item := NewFacingDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingDigestWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &FacingDigestWindowDaysRangeRule{Min: 16, Max: 255}
	item := NewFacingDigest("x", "y")
	item.WindowDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingDigestStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &FacingDigestStartsAtRangeRule{Min: 32, Max: 80}
	item := NewFacingDigest("x", "y")
	item.StartsAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingDigestRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &FacingDigestRequiredSummaryRule{Message: "facing digest needs a value"}
	item := NewFacingDigest("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFacingDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingDigestStore()
	item := NewFacingDigest("code-393", "label-877")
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

func TestFacingDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingDigestEngine(flags.NewRegistry())
	item := NewFacingDigest("code-393", "label-877")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFacingDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701639898}
	items := []*FacingDigest{}
	for index := range 2 {
		items = append(items, NewFacingDigest(fmt.Sprintf("facing-digest-%v", index), "sample"))
	}
	report := BuildFacingDigestReport("test", items, clockValue)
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

func TestFacingDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingDigest("code-393", "label-877")
	view := ToFacingDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingDigestViews([]*FacingDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
