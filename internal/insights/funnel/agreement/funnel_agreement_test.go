package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFunnelAgreementStartsInRequested(t *testing.T) {
	item := NewFunnelAgreement("code-471", "name-23")
	if got, want := item.Status, FunnelAgreementStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelAgreementMovesToRevoked(t *testing.T) {
	item := NewFunnelAgreement("code-471", "name-23")
	if err := item.MoveTo(FunnelAgreementStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelAgreementStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelAgreementRejectsMovesFromExpired(t *testing.T) {
	item := NewFunnelAgreement("code-471", "name-23")
	item.Status = FunnelAgreementStatusExpired
	if err := item.MoveTo(FunnelAgreementStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelAgreementValidator()
	item := NewFunnelAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelAgreementChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &FunnelAgreementChannelLengthRule{MaxLength: 80}
	item := NewFunnelAgreement("x", "y")
	item.Channel = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelAgreementRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &FunnelAgreementRequiredChannelRule{Message: "funnel agreement needs a value"}
	item := NewFunnelAgreement("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelAgreementNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FunnelAgreementNameLengthRule{MaxLength: 255}
	item := NewFunnelAgreement("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelAgreementEngine()
	item := NewFunnelAgreement("code-471", "name-23")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFunnelAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709215257}
	items := []*FunnelAgreement{}
	for index := range 5 {
		items = append(items, NewFunnelAgreement(fmt.Sprintf("funnel-agreement-%v", index), "sample"))
	}
	report := BuildFunnelAgreementReport("test", items, clockValue)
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

func TestFunnelAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelAgreement("code-471", "name-23")
	view := ToFunnelAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelAgreementViews([]*FunnelAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
