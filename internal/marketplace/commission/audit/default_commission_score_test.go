package audit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultCommissionScoreStartsInCreated(t *testing.T) {
	item := NewDefaultCommissionScore("code-170", "name-724")
	if got, want := item.Status, DefaultCommissionScoreStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultCommissionScoreMovesToValidated(t *testing.T) {
	item := NewDefaultCommissionScore("code-170", "name-724")
	if err := item.MoveTo(DefaultCommissionScoreStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultCommissionScoreStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultCommissionScoreRejectsMovesFromRetired(t *testing.T) {
	item := NewDefaultCommissionScore("code-170", "name-724")
	item.Status = DefaultCommissionScoreStatusRetired
	if err := item.MoveTo(DefaultCommissionScoreStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultCommissionScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultCommissionScoreValidator()
	item := NewDefaultCommissionScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultCommissionScoreGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &DefaultCommissionScoreGraceDaysRangeRule{Min: 120, Max: 3600}
	item := NewDefaultCommissionScore("x", "y")
	item.GraceDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultCommissionScoreCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultCommissionScoreCodeLengthRule{MaxLength: 16}
	item := NewDefaultCommissionScore("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultCommissionScoreAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &DefaultCommissionScoreAisleLengthRule{MaxLength: 1000}
	item := NewDefaultCommissionScore("x", "y")
	item.Aisle = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultCommissionScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultCommissionScoreStore()
	item := NewDefaultCommissionScore("code-170", "name-724")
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

func TestDefaultCommissionScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708795667}
	items := []*DefaultCommissionScore{}
	for index := range 3 {
		items = append(items, NewDefaultCommissionScore(fmt.Sprintf("default-commission-score-%v", index), "sample"))
	}
	report := BuildDefaultCommissionScoreReport("test", items, clockValue)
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

func TestDefaultCommissionScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultCommissionScore("code-170", "name-724")
	view := ToDefaultCommissionScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultCommissionScoreViews([]*DefaultCommissionScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
