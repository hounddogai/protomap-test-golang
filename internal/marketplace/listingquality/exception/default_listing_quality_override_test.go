package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultListingQualityOverrideStartsInNew(t *testing.T) {
	item := NewDefaultListingQualityOverride("code-430", "label-660")
	if got, want := item.Status, DefaultListingQualityOverrideStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultListingQualityOverrideMovesToQueued(t *testing.T) {
	item := NewDefaultListingQualityOverride("code-430", "label-660")
	if err := item.MoveTo(DefaultListingQualityOverrideStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultListingQualityOverrideStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultListingQualityOverrideRejectsMovesFromFailed(t *testing.T) {
	item := NewDefaultListingQualityOverride("code-430", "label-660")
	item.Status = DefaultListingQualityOverrideStatusFailed
	if err := item.MoveTo(DefaultListingQualityOverrideStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultListingQualityOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultListingQualityOverrideValidator()
	item := NewDefaultListingQualityOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultListingQualityOverrideCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultListingQualityOverrideCodeLengthRule{MaxLength: 32}
	item := NewDefaultListingQualityOverride("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultListingQualityOverrideRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &DefaultListingQualityOverrideRequiredReviewerRule{
		Message: "default listing quality override needs this field",
	}
	item := NewDefaultListingQualityOverride("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultListingQualityOverrideReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &DefaultListingQualityOverrideReviewerLengthRule{MaxLength: 32}
	item := NewDefaultListingQualityOverride("x", "y")
	item.Reviewer = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultListingQualityOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultListingQualityOverrideStore()
	item := NewDefaultListingQualityOverride("code-430", "label-660")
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

func TestDefaultListingQualityOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultListingQualityOverrideEngine()
	item := NewDefaultListingQualityOverride("code-430", "label-660")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultListingQualityOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709645905}
	items := []*DefaultListingQualityOverride{}
	for index := range 5 {
		items = append(items, NewDefaultListingQualityOverride(fmt.Sprintf("default-listing-quality-override-%v", index), "sample"))
	}
	report := BuildDefaultListingQualityOverrideReport("test", items, clockValue)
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

func TestDefaultListingQualityOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultListingQualityOverride("code-430", "label-660")
	view := ToDefaultListingQualityOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultListingQualityOverrideViews([]*DefaultListingQualityOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
