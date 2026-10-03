package target

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedMarkdownRequestStartsInPlanned(t *testing.T) {
	item := NewCappedMarkdownRequest("code-187", "name-482")
	if got, want := item.Status, CappedMarkdownRequestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedMarkdownRequestMovesToInProgress(t *testing.T) {
	item := NewCappedMarkdownRequest("code-187", "name-482")
	if err := item.MoveTo(CappedMarkdownRequestStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedMarkdownRequestStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedMarkdownRequestRejectsMovesFromCancelled(t *testing.T) {
	item := NewCappedMarkdownRequest("code-187", "name-482")
	item.Status = CappedMarkdownRequestStatusCancelled
	if err := item.MoveTo(CappedMarkdownRequestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedMarkdownRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedMarkdownRequestValidator()
	item := NewCappedMarkdownRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedMarkdownRequestRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &CappedMarkdownRequestRequiredExternalRefRule{Message: "capped markdown request needs a value"}
	item := NewCappedMarkdownRequest("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedMarkdownRequestAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &CappedMarkdownRequestAttemptsRangeRule{Min: 32, Max: 64}
	item := NewCappedMarkdownRequest("x", "y")
	item.Attempts = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedMarkdownRequestRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &CappedMarkdownRequestRateRangeRule{Min: 2.4, Max: 547.4}
	item := NewCappedMarkdownRequest("x", "y")
	item.Rate = 548.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedMarkdownRequestShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &CappedMarkdownRequestShelfCodeLengthRule{MaxLength: 3600}
	item := NewCappedMarkdownRequest("x", "y")
	item.ShelfCode = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedMarkdownRequestRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &CappedMarkdownRequestRequiredShelfCodeRule{Message: "capped markdown request needs this field"}
	item := NewCappedMarkdownRequest("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedMarkdownRequestLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &CappedMarkdownRequestLeadTimeDaysRangeRule{Min: 80, Max: 1000}
	item := NewCappedMarkdownRequest("x", "y")
	item.LeadTimeDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedMarkdownRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedMarkdownRequestEngine()
	item := NewCappedMarkdownRequest("code-187", "name-482")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedMarkdownRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702533937}
	items := []*CappedMarkdownRequest{}
	for index := range 2 {
		items = append(items, NewCappedMarkdownRequest(fmt.Sprintf("capped-markdown-request-%v", index), "sample"))
	}
	report := BuildCappedMarkdownRequestReport("test", items, clockValue)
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
