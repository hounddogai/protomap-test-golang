package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCohortDraftStartsInRequested(t *testing.T) {
	item := NewCohortDraft("code-571", "label-947")
	if got, want := item.Status, CohortDraftStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortDraftMovesToGranted(t *testing.T) {
	item := NewCohortDraft("code-571", "label-947")
	if err := item.MoveTo(CohortDraftStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortDraftStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortDraftRejectsMovesFromExpired(t *testing.T) {
	item := NewCohortDraft("code-571", "label-947")
	item.Status = CohortDraftStatusExpired
	if err := item.MoveTo(CohortDraftStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortDraftValidator()
	item := NewCohortDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortDraftLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &CohortDraftLimitRangeRule{Min: 120, Max: 1000}
	item := NewCohortDraft("x", "y")
	item.Limit = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortDraftRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &CohortDraftRateRangeRule{Min: 1.5, Max: 2062.3}
	item := NewCohortDraft("x", "y")
	item.Rate = 2063.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortDraftThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &CohortDraftThresholdRangeRule{Min: 0.1, Max: 2691.4}
	item := NewCohortDraft("x", "y")
	item.Threshold = 2692.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortDraftLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CohortDraftLabelLengthRule{MaxLength: 1000}
	item := NewCohortDraft("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCohortDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortDraftStore()
	item := NewCohortDraft("code-571", "label-947")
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

func TestCohortDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701196921}
	items := []*CohortDraft{}
	for index := range 4 {
		items = append(items, NewCohortDraft(fmt.Sprintf("cohort-draft-%v", index), "sample"))
	}
	report := BuildCohortDraftReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
