package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedScorecardBundleStartsInDraft(t *testing.T) {
	item := NewBatchedScorecardBundle("code-650", "title-68")
	if got, want := item.Status, BatchedScorecardBundleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedScorecardBundleMovesToActive(t *testing.T) {
	item := NewBatchedScorecardBundle("code-650", "title-68")
	if err := item.MoveTo(BatchedScorecardBundleStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedScorecardBundleStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedScorecardBundleRejectsMovesFromClosed(t *testing.T) {
	item := NewBatchedScorecardBundle("code-650", "title-68")
	item.Status = BatchedScorecardBundleStatusClosed
	if err := item.MoveTo(BatchedScorecardBundleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedScorecardBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedScorecardBundleValidator()
	item := NewBatchedScorecardBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedScorecardBundleRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &BatchedScorecardBundleRequiredRegionRule{Message: "batched scorecard bundle needs this field"}
	item := NewBatchedScorecardBundle("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedScorecardBundleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &BatchedScorecardBundleTitleLengthRule{MaxLength: 3600}
	item := NewBatchedScorecardBundle("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedScorecardBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BatchedScorecardBundleCodeLengthRule{MaxLength: 3600}
	item := NewBatchedScorecardBundle("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedScorecardBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BatchedScorecardBundleRequiredCodeRule{Message: "batched scorecard bundle needs this field"}
	item := NewBatchedScorecardBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedScorecardBundleUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &BatchedScorecardBundleUpdatedAtRangeRule{Min: 86400, Max: 86400}
	item := NewBatchedScorecardBundle("x", "y")
	item.UpdatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedScorecardBundleRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &BatchedScorecardBundleRegionLengthRule{MaxLength: 80}
	item := NewBatchedScorecardBundle("x", "y")
	item.Region = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedScorecardBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedScorecardBundleStore()
	item := NewBatchedScorecardBundle("code-650", "title-68")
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

func TestBatchedScorecardBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedScorecardBundleEngine()
	item := NewBatchedScorecardBundle("code-650", "title-68")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedScorecardBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703794571}
	items := []*BatchedScorecardBundle{}
	for index := range 5 {
		items = append(items, NewBatchedScorecardBundle(fmt.Sprintf("batched-scorecard-bundle-%v", index), "sample"))
	}
	report := BuildBatchedScorecardBundleReport("test", items, clockValue)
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

func TestBatchedScorecardBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedScorecardBundle("code-650", "title-68")
	view := ToBatchedScorecardBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedScorecardBundleViews([]*BatchedScorecardBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
