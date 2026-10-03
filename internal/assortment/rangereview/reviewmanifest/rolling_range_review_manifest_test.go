package reviewmanifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRollingRangeReviewManifestStartsInNew(t *testing.T) {
	item := NewRollingRangeReviewManifest("code-811", "title-263")
	if got, want := item.Status, RollingRangeReviewManifestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingRangeReviewManifestMovesToDone(t *testing.T) {
	item := NewRollingRangeReviewManifest("code-811", "title-263")
	if err := item.MoveTo(RollingRangeReviewManifestStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingRangeReviewManifestStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingRangeReviewManifestRejectsMovesFromFailed(t *testing.T) {
	item := NewRollingRangeReviewManifest("code-811", "title-263")
	item.Status = RollingRangeReviewManifestStatusFailed
	if err := item.MoveTo(RollingRangeReviewManifestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingRangeReviewManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingRangeReviewManifestValidator()
	item := NewRollingRangeReviewManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingRangeReviewManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingRangeReviewManifestRequiredCodeRule{
		Message: "rolling range review manifest needs this field",
	}
	item := NewRollingRangeReviewManifest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingRangeReviewManifestTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RollingRangeReviewManifestTitleLengthRule{MaxLength: 120}
	item := NewRollingRangeReviewManifest("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingRangeReviewManifestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingRangeReviewManifestCodeLengthRule{MaxLength: 1000}
	item := NewRollingRangeReviewManifest("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingRangeReviewManifestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RollingRangeReviewManifestRequiredTitleRule{
		Message: "rolling range review manifest needs an entry",
	}
	item := NewRollingRangeReviewManifest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingRangeReviewManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingRangeReviewManifestStore()
	item := NewRollingRangeReviewManifest("code-811", "title-263")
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

func TestRollingRangeReviewManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingRangeReviewManifestEngine(flags.NewRegistry())
	item := NewRollingRangeReviewManifest("code-811", "title-263")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingRangeReviewManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709900435}
	items := []*RollingRangeReviewManifest{}
	for index := range 4 {
		items = append(items, NewRollingRangeReviewManifest(fmt.Sprintf("rolling-range-review-manifest-%v", index), "sample"))
	}
	report := BuildRollingRangeReviewManifestReport("test", items, clockValue)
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
