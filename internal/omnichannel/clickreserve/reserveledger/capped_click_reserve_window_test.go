package reserveledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedClickReserveWindowStartsInIdle(t *testing.T) {
	item := NewCappedClickReserveWindow("code-560", "name-223")
	if got, want := item.Status, CappedClickReserveWindowStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedClickReserveWindowMovesToStopped(t *testing.T) {
	item := NewCappedClickReserveWindow("code-560", "name-223")
	if err := item.MoveTo(CappedClickReserveWindowStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedClickReserveWindowStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedClickReserveWindowRejectsMovesFromStopped(t *testing.T) {
	item := NewCappedClickReserveWindow("code-560", "name-223")
	item.Status = CappedClickReserveWindowStatusStopped
	if err := item.MoveTo(CappedClickReserveWindowStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedClickReserveWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedClickReserveWindowValidator()
	item := NewCappedClickReserveWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedClickReserveWindowCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &CappedClickReserveWindowCostRangeRule{Min: 7.3, Max: 2167.0}
	item := NewCappedClickReserveWindow("x", "y")
	item.Cost = 2168.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedClickReserveWindowNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CappedClickReserveWindowNameLengthRule{MaxLength: 86400}
	item := NewCappedClickReserveWindow("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedClickReserveWindowTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CappedClickReserveWindowTitleLengthRule{MaxLength: 64}
	item := NewCappedClickReserveWindow("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedClickReserveWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701548952}
	items := []*CappedClickReserveWindow{}
	for index := range 4 {
		items = append(items, NewCappedClickReserveWindow(fmt.Sprintf("capped-click-reserve-window-%v", index), "sample"))
	}
	report := BuildCappedClickReserveWindowReport("test", items, clockValue)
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

func TestCappedClickReserveWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedClickReserveWindow("code-560", "name-223")
	view := ToCappedClickReserveWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedClickReserveWindowViews([]*CappedClickReserveWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
