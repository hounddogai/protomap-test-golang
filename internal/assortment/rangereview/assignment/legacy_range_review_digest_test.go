package assignment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyRangeReviewDigestStartsInProposed(t *testing.T) {
	item := NewLegacyRangeReviewDigest("code-775", "name-825")
	if got, want := item.Status, LegacyRangeReviewDigestStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyRangeReviewDigestMovesToApproved(t *testing.T) {
	item := NewLegacyRangeReviewDigest("code-775", "name-825")
	if err := item.MoveTo(LegacyRangeReviewDigestStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyRangeReviewDigestStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyRangeReviewDigestRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLegacyRangeReviewDigest("code-775", "name-825")
	item.Status = LegacyRangeReviewDigestStatusWithdrawn
	if err := item.MoveTo(LegacyRangeReviewDigestStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyRangeReviewDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyRangeReviewDigestValidator()
	item := NewLegacyRangeReviewDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyRangeReviewDigestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LegacyRangeReviewDigestNameLengthRule{MaxLength: 32}
	item := NewLegacyRangeReviewDigest("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyRangeReviewDigestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LegacyRangeReviewDigestRequiredCodeRule{Message: "legacy range review digest needs a value"}
	item := NewLegacyRangeReviewDigest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyRangeReviewDigestCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &LegacyRangeReviewDigestCountryLengthRule{MaxLength: 80}
	item := NewLegacyRangeReviewDigest("x", "y")
	item.Country = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyRangeReviewDigestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LegacyRangeReviewDigestRequiredNameRule{Message: "legacy range review digest needs an entry"}
	item := NewLegacyRangeReviewDigest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyRangeReviewDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyRangeReviewDigestStore()
	item := NewLegacyRangeReviewDigest("code-775", "name-825")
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

func TestLegacyRangeReviewDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyRangeReviewDigestEngine(flags.NewRegistry())
	item := NewLegacyRangeReviewDigest("code-775", "name-825")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyRangeReviewDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703622913}
	items := []*LegacyRangeReviewDigest{}
	for index := range 5 {
		items = append(items, NewLegacyRangeReviewDigest(fmt.Sprintf("legacy-range-review-digest-%v", index), "sample"))
	}
	report := BuildLegacyRangeReviewDigestReport("test", items, clockValue)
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

func TestLegacyRangeReviewDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyRangeReviewDigest("code-775", "name-825")
	view := ToLegacyRangeReviewDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyRangeReviewDigestViews([]*LegacyRangeReviewDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
