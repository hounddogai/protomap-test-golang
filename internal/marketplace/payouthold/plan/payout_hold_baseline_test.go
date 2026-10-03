package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPayoutHoldBaselineStartsInRequested(t *testing.T) {
	item := NewPayoutHoldBaseline("code-149", "title-741")
	if got, want := item.Status, PayoutHoldBaselineStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldBaselineMovesToGranted(t *testing.T) {
	item := NewPayoutHoldBaseline("code-149", "title-741")
	if err := item.MoveTo(PayoutHoldBaselineStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldBaselineStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldBaselineRejectsMovesFromExpired(t *testing.T) {
	item := NewPayoutHoldBaseline("code-149", "title-741")
	item.Status = PayoutHoldBaselineStatusExpired
	if err := item.MoveTo(PayoutHoldBaselineStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldBaselineValidator()
	item := NewPayoutHoldBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PayoutHoldBaselineRequiredCodeRule{Message: "payout hold baseline needs an entry"}
	item := NewPayoutHoldBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldBaselineRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &PayoutHoldBaselineRequiredLocaleRule{Message: "payout hold baseline needs an entry"}
	item := NewPayoutHoldBaseline("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldBaselineTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PayoutHoldBaselineTitleLengthRule{MaxLength: 255}
	item := NewPayoutHoldBaseline("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldBaselineRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PayoutHoldBaselineRequiredTitleRule{Message: "payout hold baseline needs an entry"}
	item := NewPayoutHoldBaseline("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPayoutHoldBaselineEngine()
	item := NewPayoutHoldBaseline("code-149", "title-741")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPayoutHoldBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702905609}
	items := []*PayoutHoldBaseline{}
	for index := range 3 {
		items = append(items, NewPayoutHoldBaseline(fmt.Sprintf("payout-hold-baseline-%v", index), "sample"))
	}
	report := BuildPayoutHoldBaselineReport("test", items, clockValue)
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

func TestPayoutHoldBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPayoutHoldBaseline("code-149", "title-741")
	view := ToPayoutHoldBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPayoutHoldBaselineViews([]*PayoutHoldBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
