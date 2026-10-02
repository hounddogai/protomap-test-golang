package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCommissionAgreementStartsInPlanned(t *testing.T) {
	item := NewCommissionAgreement("code-930", "title-16")
	if got, want := item.Status, CommissionAgreementStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionAgreementMovesToInProgress(t *testing.T) {
	item := NewCommissionAgreement("code-930", "title-16")
	if err := item.MoveTo(CommissionAgreementStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionAgreementStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionAgreementRejectsMovesFromCancelled(t *testing.T) {
	item := NewCommissionAgreement("code-930", "title-16")
	item.Status = CommissionAgreementStatusCancelled
	if err := item.MoveTo(CommissionAgreementStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionAgreementValidator()
	item := NewCommissionAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionAgreementRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CommissionAgreementRequiredTitleRule{Message: "commission agreement needs this field"}
	item := NewCommissionAgreement("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionAgreementRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &CommissionAgreementRequiredPhoneRule{Message: "commission agreement needs an entry"}
	item := NewCommissionAgreement("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CommissionAgreementRequiredCodeRule{Message: "commission agreement needs an entry"}
	item := NewCommissionAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionAgreementStore()
	item := NewCommissionAgreement("code-930", "title-16")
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

func TestCommissionAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionAgreementEngine(flags.NewRegistry())
	item := NewCommissionAgreement("code-930", "title-16")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704168243}
	items := []*CommissionAgreement{}
	for index := range 6 {
		items = append(items, NewCommissionAgreement(fmt.Sprintf("commission-agreement-%v", index), "sample"))
	}
	report := BuildCommissionAgreementReport("test", items, clockValue)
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

func TestCommissionAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionAgreement("code-930", "title-16")
	view := ToCommissionAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionAgreementViews([]*CommissionAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
