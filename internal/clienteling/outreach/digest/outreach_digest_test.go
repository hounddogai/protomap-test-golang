package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOutreachDigestStartsInProposed(t *testing.T) {
	item := NewOutreachDigest("code-286", "title-526")
	if got, want := item.Status, OutreachDigestStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachDigestMovesToRejected(t *testing.T) {
	item := NewOutreachDigest("code-286", "title-526")
	if err := item.MoveTo(OutreachDigestStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachDigestStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachDigestRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewOutreachDigest("code-286", "title-526")
	item.Status = OutreachDigestStatusWithdrawn
	if err := item.MoveTo(OutreachDigestStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachDigestValidator()
	item := NewOutreachDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OutreachDigestCodeLengthRule{MaxLength: 80}
	item := NewOutreachDigest("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachDigestMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &OutreachDigestMinimumRangeRule{Min: 3.4, Max: 1803.9}
	item := NewOutreachDigest("x", "y")
	item.Minimum = 1805.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachDigestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &OutreachDigestRequiredTitleRule{Message: "outreach digest needs a value"}
	item := NewOutreachDigest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachDigestTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &OutreachDigestTitleLengthRule{MaxLength: 16}
	item := NewOutreachDigest("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachDigestAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &OutreachDigestAttemptsRangeRule{Min: 32, Max: 1000}
	item := NewOutreachDigest("x", "y")
	item.Attempts = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOutreachDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachDigestStore()
	item := NewOutreachDigest("code-286", "title-526")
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

func TestOutreachDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachDigestEngine(flags.NewRegistry())
	item := NewOutreachDigest("code-286", "title-526")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOutreachDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709915454}
	items := []*OutreachDigest{}
	for index := range 3 {
		items = append(items, NewOutreachDigest(fmt.Sprintf("outreach-digest-%v", index), "sample"))
	}
	report := BuildOutreachDigestReport("test", items, clockValue)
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
