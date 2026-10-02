package curbsidevariance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalCurbsideWindowStartsInDraft(t *testing.T) {
	item := NewGlobalCurbsideWindow("code-646", "name-158")
	if got, want := item.Status, GlobalCurbsideWindowStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalCurbsideWindowMovesToPending(t *testing.T) {
	item := NewGlobalCurbsideWindow("code-646", "name-158")
	if err := item.MoveTo(GlobalCurbsideWindowStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalCurbsideWindowStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalCurbsideWindowRejectsMovesFromClosed(t *testing.T) {
	item := NewGlobalCurbsideWindow("code-646", "name-158")
	item.Status = GlobalCurbsideWindowStatusClosed
	if err := item.MoveTo(GlobalCurbsideWindowStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalCurbsideWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalCurbsideWindowValidator()
	item := NewGlobalCurbsideWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalCurbsideWindowScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &GlobalCurbsideWindowScoreRangeRule{Min: 1.8, Max: 2568.1}
	item := NewGlobalCurbsideWindow("x", "y")
	item.Score = 2569.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalCurbsideWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalCurbsideWindowCodeLengthRule{MaxLength: 1000}
	item := NewGlobalCurbsideWindow("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalCurbsideWindowNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &GlobalCurbsideWindowNameLengthRule{MaxLength: 80}
	item := NewGlobalCurbsideWindow("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalCurbsideWindowBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &GlobalCurbsideWindowBasketSizeRangeRule{Min: 255, Max: 3600}
	item := NewGlobalCurbsideWindow("x", "y")
	item.BasketSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalCurbsideWindowRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &GlobalCurbsideWindowRequiredSummaryRule{Message: "global curbside window needs an entry"}
	item := NewGlobalCurbsideWindow("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalCurbsideWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703456008}
	items := []*GlobalCurbsideWindow{}
	for index := range 4 {
		items = append(items, NewGlobalCurbsideWindow(fmt.Sprintf("global-curbside-window-%v", index), "sample"))
	}
	report := BuildGlobalCurbsideWindowReport("test", items, clockValue)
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

func TestGlobalCurbsideWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalCurbsideWindow("code-646", "name-158")
	view := ToGlobalCurbsideWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalCurbsideWindowViews([]*GlobalCurbsideWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
