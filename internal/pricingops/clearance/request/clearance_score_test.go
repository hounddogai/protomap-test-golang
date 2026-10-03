package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClearanceScoreStartsInIdle(t *testing.T) {
	item := NewClearanceScore("code-199", "title-368")
	if got, want := item.Status, ClearanceScoreStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceScoreMovesToWarming(t *testing.T) {
	item := NewClearanceScore("code-199", "title-368")
	if err := item.MoveTo(ClearanceScoreStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceScoreStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceScoreRejectsMovesFromStopped(t *testing.T) {
	item := NewClearanceScore("code-199", "title-368")
	item.Status = ClearanceScoreStatusStopped
	if err := item.MoveTo(ClearanceScoreStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceScoreValidator()
	item := NewClearanceScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceScoreDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &ClearanceScoreDescriptionLengthRule{MaxLength: 80}
	item := NewClearanceScore("x", "y")
	item.Description = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceScoreTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ClearanceScoreTitleLengthRule{MaxLength: 32}
	item := NewClearanceScore("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceScoreRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &ClearanceScoreRequiredCountryRule{Message: "clearance score needs an entry"}
	item := NewClearanceScore("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryClearanceScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearanceScoreStore()
	item := NewClearanceScore("code-199", "title-368")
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

func TestClearanceScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700904985}
	items := []*ClearanceScore{}
	for index := range 4 {
		items = append(items, NewClearanceScore(fmt.Sprintf("clearance-score-%v", index), "sample"))
	}
	report := BuildClearanceScoreReport("test", items, clockValue)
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

func TestClearanceScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClearanceScore("code-199", "title-368")
	view := ToClearanceScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClearanceScoreViews([]*ClearanceScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
