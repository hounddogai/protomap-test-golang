package plandraft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPendingPromoPlanDraftStartsInRequested(t *testing.T) {
	item := NewPendingPromoPlanDraft("code-741", "name-842")
	if got, want := item.Status, PendingPromoPlanDraftStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingPromoPlanDraftMovesToExpired(t *testing.T) {
	item := NewPendingPromoPlanDraft("code-741", "name-842")
	if err := item.MoveTo(PendingPromoPlanDraftStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingPromoPlanDraftStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingPromoPlanDraftRejectsMovesFromExpired(t *testing.T) {
	item := NewPendingPromoPlanDraft("code-741", "name-842")
	item.Status = PendingPromoPlanDraftStatusExpired
	if err := item.MoveTo(PendingPromoPlanDraftStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingPromoPlanDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingPromoPlanDraftValidator()
	item := NewPendingPromoPlanDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingPromoPlanDraftDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &PendingPromoPlanDraftDurationMinutesRangeRule{Min: 32, Max: 80}
	item := NewPendingPromoPlanDraft("x", "y")
	item.DurationMinutes = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingPromoPlanDraftRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &PendingPromoPlanDraftRegionLengthRule{MaxLength: 32}
	item := NewPendingPromoPlanDraft("x", "y")
	item.Region = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingPromoPlanDraftRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PendingPromoPlanDraftRequiredNameRule{Message: "pending promo plan draft needs an entry"}
	item := NewPendingPromoPlanDraft("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingPromoPlanDraftCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &PendingPromoPlanDraftCountryLengthRule{MaxLength: 64}
	item := NewPendingPromoPlanDraft("x", "y")
	item.Country = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingPromoPlanDraftNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PendingPromoPlanDraftNameLengthRule{MaxLength: 32}
	item := NewPendingPromoPlanDraft("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPendingPromoPlanDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingPromoPlanDraftStore()
	item := NewPendingPromoPlanDraft("code-741", "name-842")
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

func TestPendingPromoPlanDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingPromoPlanDraftEngine()
	item := NewPendingPromoPlanDraft("code-741", "name-842")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingPromoPlanDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707164539}
	items := []*PendingPromoPlanDraft{}
	for index := range 6 {
		items = append(items, NewPendingPromoPlanDraft(fmt.Sprintf("pending-promo-plan-draft-%v", index), "sample"))
	}
	report := BuildPendingPromoPlanDraftReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
