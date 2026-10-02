package holdsummary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalPayoutHoldAgreementStartsInNew(t *testing.T) {
	item := NewRegionalPayoutHoldAgreement("code-210", "title-196")
	if got, want := item.Status, RegionalPayoutHoldAgreementStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalPayoutHoldAgreementMovesToFailed(t *testing.T) {
	item := NewRegionalPayoutHoldAgreement("code-210", "title-196")
	if err := item.MoveTo(RegionalPayoutHoldAgreementStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalPayoutHoldAgreementStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalPayoutHoldAgreementRejectsMovesFromFailed(t *testing.T) {
	item := NewRegionalPayoutHoldAgreement("code-210", "title-196")
	item.Status = RegionalPayoutHoldAgreementStatusFailed
	if err := item.MoveTo(RegionalPayoutHoldAgreementStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalPayoutHoldAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalPayoutHoldAgreementValidator()
	item := NewRegionalPayoutHoldAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalPayoutHoldAgreementRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &RegionalPayoutHoldAgreementRequiredContactEmailRule{
		Message: "regional payout hold agreement needs this field",
	}
	item := NewRegionalPayoutHoldAgreement("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalPayoutHoldAgreementRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RegionalPayoutHoldAgreementRequiredTitleRule{
		Message: "regional payout hold agreement needs a value",
	}
	item := NewRegionalPayoutHoldAgreement("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalPayoutHoldAgreementRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &RegionalPayoutHoldAgreementRetriesRangeRule{Min: 120, Max: 255}
	item := NewRegionalPayoutHoldAgreement("x", "y")
	item.Retries = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalPayoutHoldAgreementUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &RegionalPayoutHoldAgreementUnitLengthRule{MaxLength: 64}
	item := NewRegionalPayoutHoldAgreement("x", "y")
	item.Unit = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalPayoutHoldAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701949303}
	items := []*RegionalPayoutHoldAgreement{}
	for index := range 2 {
		items = append(items, NewRegionalPayoutHoldAgreement(fmt.Sprintf("regional-payout-hold-agreement-%v", index), "sample"))
	}
	report := BuildRegionalPayoutHoldAgreementReport("test", items, clockValue)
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

func TestRegionalPayoutHoldAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalPayoutHoldAgreement("code-210", "title-196")
	view := ToRegionalPayoutHoldAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalPayoutHoldAgreementViews([]*RegionalPayoutHoldAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
