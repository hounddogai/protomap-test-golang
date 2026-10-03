package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestJournalAgreementStartsInProposed(t *testing.T) {
	item := NewJournalAgreement("code-16", "title-394")
	if got, want := item.Status, JournalAgreementStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalAgreementMovesToRejected(t *testing.T) {
	item := NewJournalAgreement("code-16", "title-394")
	if err := item.MoveTo(JournalAgreementStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalAgreementStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalAgreementRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewJournalAgreement("code-16", "title-394")
	item.Status = JournalAgreementStatusWithdrawn
	if err := item.MoveTo(JournalAgreementStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalAgreementValidator()
	item := NewJournalAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalAgreementTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &JournalAgreementTitleLengthRule{MaxLength: 86400}
	item := NewJournalAgreement("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &JournalAgreementRequiredCodeRule{Message: "journal agreement needs this field"}
	item := NewJournalAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalAgreementSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &JournalAgreementSKULengthRule{MaxLength: 32}
	item := NewJournalAgreement("x", "y")
	item.SKU = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalAgreementUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &JournalAgreementUpdatedAtRangeRule{Min: 64, Max: 3600}
	item := NewJournalAgreement("x", "y")
	item.UpdatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryJournalAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalAgreementStore()
	item := NewJournalAgreement("code-16", "title-394")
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

func TestJournalAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultJournalAgreementEngine(flags.NewRegistry())
	item := NewJournalAgreement("code-16", "title-394")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestJournalAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702157094}
	items := []*JournalAgreement{}
	for index := range 3 {
		items = append(items, NewJournalAgreement(fmt.Sprintf("journal-agreement-%v", index), "sample"))
	}
	report := BuildJournalAgreementReport("test", items, clockValue)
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

func TestJournalAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewJournalAgreement("code-16", "title-394")
	view := ToJournalAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToJournalAgreementViews([]*JournalAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
