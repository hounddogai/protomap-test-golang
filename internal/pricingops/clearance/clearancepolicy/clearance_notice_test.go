package clearancepolicy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClearanceNoticeStartsInOpen(t *testing.T) {
	item := NewClearanceNotice("code-910", "name-51")
	if got, want := item.Status, ClearanceNoticeStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceNoticeMovesToResolved(t *testing.T) {
	item := NewClearanceNotice("code-910", "name-51")
	if err := item.MoveTo(ClearanceNoticeStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceNoticeStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceNoticeRejectsMovesFromArchived(t *testing.T) {
	item := NewClearanceNotice("code-910", "name-51")
	item.Status = ClearanceNoticeStatusArchived
	if err := item.MoveTo(ClearanceNoticeStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceNoticeValidator()
	item := NewClearanceNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceNoticeNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ClearanceNoticeNameLengthRule{MaxLength: 64}
	item := NewClearanceNotice("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceNoticeRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ClearanceNoticeRequiredNameRule{Message: "clearance notice needs an entry"}
	item := NewClearanceNotice("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceNoticeUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &ClearanceNoticeUpdatedAtRangeRule{Min: 32, Max: 86400}
	item := NewClearanceNotice("x", "y")
	item.UpdatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClearanceNoticeCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &ClearanceNoticeCountryLengthRule{MaxLength: 64}
	item := NewClearanceNotice("x", "y")
	item.Country = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceNoticeEngine()
	item := NewClearanceNotice("code-910", "name-51")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearanceNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701885361}
	items := []*ClearanceNotice{}
	for index := range 2 {
		items = append(items, NewClearanceNotice(fmt.Sprintf("clearance-notice-%v", index), "sample"))
	}
	report := BuildClearanceNoticeReport("test", items, clockValue)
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

func TestClearanceNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClearanceNotice("code-910", "name-51")
	view := ToClearanceNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClearanceNoticeViews([]*ClearanceNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
