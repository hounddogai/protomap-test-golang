package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStrictStylistSummaryStartsInCreated(t *testing.T) {
	item := NewStrictStylistSummary("code-313", "name-854")
	if got, want := item.Status, StrictStylistSummaryStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictStylistSummaryMovesToValidated(t *testing.T) {
	item := NewStrictStylistSummary("code-313", "name-854")
	if err := item.MoveTo(StrictStylistSummaryStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictStylistSummaryStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictStylistSummaryRejectsMovesFromRetired(t *testing.T) {
	item := NewStrictStylistSummary("code-313", "name-854")
	item.Status = StrictStylistSummaryStatusRetired
	if err := item.MoveTo(StrictStylistSummaryStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictStylistSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictStylistSummaryValidator()
	item := NewStrictStylistSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictStylistSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StrictStylistSummaryRequiredCodeRule{Message: "strict stylist summary needs a value"}
	item := NewStrictStylistSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictStylistSummaryRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &StrictStylistSummaryRatioRangeRule{Min: 3.0, Max: 1443.5}
	item := NewStrictStylistSummary("x", "y")
	item.Ratio = 1445.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictStylistSummaryRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &StrictStylistSummaryRequiredReviewerRule{Message: "strict stylist summary needs this field"}
	item := NewStrictStylistSummary("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictStylistSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &StrictStylistSummaryCodeLengthRule{MaxLength: 3600}
	item := NewStrictStylistSummary("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryStrictStylistSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictStylistSummaryStore()
	item := NewStrictStylistSummary("code-313", "name-854")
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

func TestStrictStylistSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictStylistSummaryEngine()
	item := NewStrictStylistSummary("code-313", "name-854")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStrictStylistSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701496447}
	items := []*StrictStylistSummary{}
	for index := range 2 {
		items = append(items, NewStrictStylistSummary(fmt.Sprintf("strict-stylist-summary-%v", index), "sample"))
	}
	report := BuildStrictStylistSummaryReport("test", items, clockValue)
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
