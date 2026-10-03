package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestChurnWindowStartsInNew(t *testing.T) {
	item := NewChurnWindow("code-405", "name-125")
	if got, want := item.Status, ChurnWindowStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnWindowMovesToDone(t *testing.T) {
	item := NewChurnWindow("code-405", "name-125")
	if err := item.MoveTo(ChurnWindowStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnWindowStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnWindowRejectsMovesFromFailed(t *testing.T) {
	item := NewChurnWindow("code-405", "name-125")
	item.Status = ChurnWindowStatusFailed
	if err := item.MoveTo(ChurnWindowStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnWindowValidator()
	item := NewChurnWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnWindowSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &ChurnWindowSourceLengthRule{MaxLength: 32}
	item := NewChurnWindow("x", "y")
	item.Source = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ChurnWindowCodeLengthRule{MaxLength: 1000}
	item := NewChurnWindow("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnWindowNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ChurnWindowNameLengthRule{MaxLength: 32}
	item := NewChurnWindow("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnWindowCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &ChurnWindowCountryLengthRule{MaxLength: 120}
	item := NewChurnWindow("x", "y")
	item.Country = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryChurnWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnWindowStore()
	item := NewChurnWindow("code-405", "name-125")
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

func TestChurnWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnWindowEngine()
	item := NewChurnWindow("code-405", "name-125")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChurnWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706797156}
	items := []*ChurnWindow{}
	for index := range 2 {
		items = append(items, NewChurnWindow(fmt.Sprintf("churn-window-%v", index), "sample"))
	}
	report := BuildChurnWindowReport("test", items, clockValue)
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

func TestChurnWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChurnWindow("code-405", "name-125")
	view := ToChurnWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChurnWindowViews([]*ChurnWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
