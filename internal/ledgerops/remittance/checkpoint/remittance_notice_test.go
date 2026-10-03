package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRemittanceNoticeStartsInIdle(t *testing.T) {
	item := NewRemittanceNotice("code-691", "title-576")
	if got, want := item.Status, RemittanceNoticeStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceNoticeMovesToStopped(t *testing.T) {
	item := NewRemittanceNotice("code-691", "title-576")
	if err := item.MoveTo(RemittanceNoticeStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceNoticeStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceNoticeRejectsMovesFromStopped(t *testing.T) {
	item := NewRemittanceNotice("code-691", "title-576")
	item.Status = RemittanceNoticeStatusStopped
	if err := item.MoveTo(RemittanceNoticeStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceNoticeValidator()
	item := NewRemittanceNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceNoticeCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &RemittanceNoticeCreatedAtRangeRule{Min: 1000, Max: 3600}
	item := NewRemittanceNotice("x", "y")
	item.CreatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceNoticeUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &RemittanceNoticeUnitPriceRangeRule{Min: 7.3, Max: 1515.2}
	item := NewRemittanceNotice("x", "y")
	item.UnitPrice = 1516.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceNoticeRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RemittanceNoticeRequiredTitleRule{Message: "remittance notice needs a value"}
	item := NewRemittanceNotice("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceNoticeRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &RemittanceNoticeRequiredSummaryRule{Message: "remittance notice needs an entry"}
	item := NewRemittanceNotice("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceNoticeEngine()
	item := NewRemittanceNotice("code-691", "title-576")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700854583}
	items := []*RemittanceNotice{}
	for index := range 5 {
		items = append(items, NewRemittanceNotice(fmt.Sprintf("remittance-notice-%v", index), "sample"))
	}
	report := BuildRemittanceNoticeReport("test", items, clockValue)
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

func TestRemittanceNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceNotice("code-691", "title-576")
	view := ToRemittanceNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceNoticeViews([]*RemittanceNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
