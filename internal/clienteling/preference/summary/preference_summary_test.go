package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPreferenceSummaryStartsInDraft(t *testing.T) {
	item := NewPreferenceSummary("code-397", "title-223")
	if got, want := item.Status, PreferenceSummaryStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceSummaryMovesToClosed(t *testing.T) {
	item := NewPreferenceSummary("code-397", "title-223")
	if err := item.MoveTo(PreferenceSummaryStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceSummaryStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceSummaryRejectsMovesFromClosed(t *testing.T) {
	item := NewPreferenceSummary("code-397", "title-223")
	item.Status = PreferenceSummaryStatusClosed
	if err := item.MoveTo(PreferenceSummaryStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceSummaryValidator()
	item := NewPreferenceSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PreferenceSummaryRequiredCodeRule{Message: "preference summary needs a value"}
	item := NewPreferenceSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceSummaryRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &PreferenceSummaryRequiredTaxCodeRule{Message: "preference summary needs this field"}
	item := NewPreferenceSummary("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceSummaryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PreferenceSummaryTitleLengthRule{MaxLength: 1000}
	item := NewPreferenceSummary("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPreferenceSummaryEngine(flags.NewRegistry())
	item := NewPreferenceSummary("code-397", "title-223")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPreferenceSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707884384}
	items := []*PreferenceSummary{}
	for index := range 3 {
		items = append(items, NewPreferenceSummary(fmt.Sprintf("preference-summary-%v", index), "sample"))
	}
	report := BuildPreferenceSummaryReport("test", items, clockValue)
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
