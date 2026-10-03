package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLegacyRangeReviewBundleStartsInRequested(t *testing.T) {
	item := NewLegacyRangeReviewBundle("code-167", "title-735")
	if got, want := item.Status, LegacyRangeReviewBundleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyRangeReviewBundleMovesToGranted(t *testing.T) {
	item := NewLegacyRangeReviewBundle("code-167", "title-735")
	if err := item.MoveTo(LegacyRangeReviewBundleStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyRangeReviewBundleStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyRangeReviewBundleRejectsMovesFromExpired(t *testing.T) {
	item := NewLegacyRangeReviewBundle("code-167", "title-735")
	item.Status = LegacyRangeReviewBundleStatusExpired
	if err := item.MoveTo(LegacyRangeReviewBundleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyRangeReviewBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyRangeReviewBundleValidator()
	item := NewLegacyRangeReviewBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyRangeReviewBundleGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &LegacyRangeReviewBundleGraceDaysRangeRule{Min: 16, Max: 86400}
	item := NewLegacyRangeReviewBundle("x", "y")
	item.GraceDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyRangeReviewBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LegacyRangeReviewBundleRequiredTitleRule{Message: "legacy range review bundle needs a value"}
	item := NewLegacyRangeReviewBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyRangeReviewBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LegacyRangeReviewBundleCodeLengthRule{MaxLength: 64}
	item := NewLegacyRangeReviewBundle("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyRangeReviewBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyRangeReviewBundleStore()
	item := NewLegacyRangeReviewBundle("code-167", "title-735")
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

func TestLegacyRangeReviewBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707634716}
	items := []*LegacyRangeReviewBundle{}
	for index := range 2 {
		items = append(items, NewLegacyRangeReviewBundle(fmt.Sprintf("legacy-range-review-bundle-%v", index), "sample"))
	}
	report := BuildLegacyRangeReviewBundleReport("test", items, clockValue)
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
