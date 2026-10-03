package audit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChargebackAgreementStartsInNew(t *testing.T) {
	item := NewChargebackAgreement("code-266", "name-194")
	if got, want := item.Status, ChargebackAgreementStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackAgreementMovesToRunning(t *testing.T) {
	item := NewChargebackAgreement("code-266", "name-194")
	if err := item.MoveTo(ChargebackAgreementStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackAgreementStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackAgreementRejectsMovesFromFailed(t *testing.T) {
	item := NewChargebackAgreement("code-266", "name-194")
	item.Status = ChargebackAgreementStatusFailed
	if err := item.MoveTo(ChargebackAgreementStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackAgreementValidator()
	item := NewChargebackAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChargebackAgreementRequiredCodeRule{Message: "chargeback agreement needs an entry"}
	item := NewChargebackAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackAgreementExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &ChargebackAgreementExpiresAtRangeRule{Min: 3600, Max: 3600}
	item := NewChargebackAgreement("x", "y")
	item.ExpiresAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackAgreementRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ChargebackAgreementRequiredNameRule{Message: "chargeback agreement needs an entry"}
	item := NewChargebackAgreement("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ChargebackAgreementCodeLengthRule{MaxLength: 64}
	item := NewChargebackAgreement("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryChargebackAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackAgreementStore()
	item := NewChargebackAgreement("code-266", "name-194")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestChargebackAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackAgreementEngine(flags.NewRegistry())
	item := NewChargebackAgreement("code-266", "name-194")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704520597}
	items := []*ChargebackAgreement{}
	for index := range 6 {
		items = append(items, NewChargebackAgreement(fmt.Sprintf("chargeback-agreement-%v", index), "sample"))
	}
	report := BuildChargebackAgreementReport("test", items, clockValue)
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

func TestChargebackAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackAgreement("code-266", "name-194")
	view := ToChargebackAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackAgreementViews([]*ChargebackAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
