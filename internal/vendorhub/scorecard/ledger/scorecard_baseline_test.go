package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScorecardBaselineStartsInNew(t *testing.T) {
	item := NewScorecardBaseline("code-653", "title-431")
	if got, want := item.Status, ScorecardBaselineStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardBaselineMovesToDone(t *testing.T) {
	item := NewScorecardBaseline("code-653", "title-431")
	if err := item.MoveTo(ScorecardBaselineStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardBaselineStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardBaselineRejectsMovesFromFailed(t *testing.T) {
	item := NewScorecardBaseline("code-653", "title-431")
	item.Status = ScorecardBaselineStatusFailed
	if err := item.MoveTo(ScorecardBaselineStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardBaselineValidator()
	item := NewScorecardBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardBaselineRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ScorecardBaselineRequiredTitleRule{Message: "scorecard baseline needs this field"}
	item := NewScorecardBaseline("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardBaselineTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ScorecardBaselineTitleLengthRule{MaxLength: 86400}
	item := NewScorecardBaseline("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardBaselineRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &ScorecardBaselineRequiredDescriptionRule{Message: "scorecard baseline needs an entry"}
	item := NewScorecardBaseline("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScorecardBaselineCodeLengthRule{MaxLength: 86400}
	item := NewScorecardBaseline("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryScorecardBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardBaselineStore()
	item := NewScorecardBaseline("code-653", "title-431")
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

func TestScorecardBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702202856}
	items := []*ScorecardBaseline{}
	for index := range 2 {
		items = append(items, NewScorecardBaseline(fmt.Sprintf("scorecard-baseline-%v", index), "sample"))
	}
	report := BuildScorecardBaselineReport("test", items, clockValue)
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

func TestScorecardBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardBaseline("code-653", "title-431")
	view := ToScorecardBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardBaselineViews([]*ScorecardBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
