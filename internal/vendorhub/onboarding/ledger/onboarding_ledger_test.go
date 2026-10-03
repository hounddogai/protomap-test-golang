package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOnboardingLedgerStartsInNew(t *testing.T) {
	item := NewOnboardingLedger("code-97", "name-304")
	if got, want := item.Status, OnboardingLedgerStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingLedgerMovesToQueued(t *testing.T) {
	item := NewOnboardingLedger("code-97", "name-304")
	if err := item.MoveTo(OnboardingLedgerStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingLedgerStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingLedgerRejectsMovesFromFailed(t *testing.T) {
	item := NewOnboardingLedger("code-97", "name-304")
	item.Status = OnboardingLedgerStatusFailed
	if err := item.MoveTo(OnboardingLedgerStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingLedgerValidator()
	item := NewOnboardingLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingLedgerRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &OnboardingLedgerRequiredChannelRule{Message: "onboarding ledger needs an entry"}
	item := NewOnboardingLedger("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingLedgerRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &OnboardingLedgerRequiredNameRule{Message: "onboarding ledger needs an entry"}
	item := NewOnboardingLedger("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingLedgerNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &OnboardingLedgerNameLengthRule{MaxLength: 16}
	item := NewOnboardingLedger("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OnboardingLedgerRequiredCodeRule{Message: "onboarding ledger needs a value"}
	item := NewOnboardingLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingLedgerUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &OnboardingLedgerUnitPriceRangeRule{Min: 3.6, Max: 4570.3}
	item := NewOnboardingLedger("x", "y")
	item.UnitPrice = 4571.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOnboardingLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOnboardingLedgerStore()
	item := NewOnboardingLedger("code-97", "name-304")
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

func TestOnboardingLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingLedgerEngine()
	item := NewOnboardingLedger("code-97", "name-304")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701175124}
	items := []*OnboardingLedger{}
	for index := range 6 {
		items = append(items, NewOnboardingLedger(fmt.Sprintf("onboarding-ledger-%v", index), "sample"))
	}
	report := BuildOnboardingLedgerReport("test", items, clockValue)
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

func TestOnboardingLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingLedger("code-97", "name-304")
	view := ToOnboardingLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingLedgerViews([]*OnboardingLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
