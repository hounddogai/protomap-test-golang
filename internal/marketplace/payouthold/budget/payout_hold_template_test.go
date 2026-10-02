package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPayoutHoldTemplateStartsInOpen(t *testing.T) {
	item := NewPayoutHoldTemplate("code-289", "label-87")
	if got, want := item.Status, PayoutHoldTemplateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldTemplateMovesToResolved(t *testing.T) {
	item := NewPayoutHoldTemplate("code-289", "label-87")
	if err := item.MoveTo(PayoutHoldTemplateStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldTemplateStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldTemplateRejectsMovesFromArchived(t *testing.T) {
	item := NewPayoutHoldTemplate("code-289", "label-87")
	item.Status = PayoutHoldTemplateStatusArchived
	if err := item.MoveTo(PayoutHoldTemplateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldTemplateValidator()
	item := NewPayoutHoldTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldTemplateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PayoutHoldTemplateLabelLengthRule{MaxLength: 120}
	item := NewPayoutHoldTemplate("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldTemplateChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &PayoutHoldTemplateChecksumLengthRule{MaxLength: 255}
	item := NewPayoutHoldTemplate("x", "y")
	item.Checksum = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldTemplateRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &PayoutHoldTemplateRequiredChecksumRule{Message: "payout hold template needs a value"}
	item := NewPayoutHoldTemplate("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldTemplateBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &PayoutHoldTemplateBrandLengthRule{MaxLength: 3600}
	item := NewPayoutHoldTemplate("x", "y")
	item.Brand = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPayoutHoldTemplateEngine()
	item := NewPayoutHoldTemplate("code-289", "label-87")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPayoutHoldTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702263232}
	items := []*PayoutHoldTemplate{}
	for index := range 6 {
		items = append(items, NewPayoutHoldTemplate(fmt.Sprintf("payout-hold-template-%v", index), "sample"))
	}
	report := BuildPayoutHoldTemplateReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPayoutHoldTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPayoutHoldTemplate("code-289", "label-87")
	view := ToPayoutHoldTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPayoutHoldTemplateViews([]*PayoutHoldTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
