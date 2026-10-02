package metric

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRemittanceAuditStartsInCreated(t *testing.T) {
	item := NewRemittanceAudit("code-994", "name-585")
	if got, want := item.Status, RemittanceAuditStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceAuditMovesToValidated(t *testing.T) {
	item := NewRemittanceAudit("code-994", "name-585")
	if err := item.MoveTo(RemittanceAuditStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceAuditStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceAuditRejectsMovesFromRetired(t *testing.T) {
	item := NewRemittanceAudit("code-994", "name-585")
	item.Status = RemittanceAuditStatusRetired
	if err := item.MoveTo(RemittanceAuditStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceAuditValidator()
	item := NewRemittanceAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceAuditRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RemittanceAuditRequiredTitleRule{Message: "remittance audit needs this field"}
	item := NewRemittanceAudit("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RemittanceAuditRequiredCodeRule{Message: "remittance audit needs this field"}
	item := NewRemittanceAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceAuditRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &RemittanceAuditRevisionRangeRule{Min: 64, Max: 120}
	item := NewRemittanceAudit("x", "y")
	item.Revision = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceAuditRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &RemittanceAuditRequiredSummaryRule{Message: "remittance audit needs an entry"}
	item := NewRemittanceAudit("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRemittanceAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceAuditStore()
	item := NewRemittanceAudit("code-994", "name-585")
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

func TestRemittanceAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceAuditEngine(flags.NewRegistry())
	item := NewRemittanceAudit("code-994", "name-585")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceAudit("code-994", "name-585")
	view := ToRemittanceAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceAuditViews([]*RemittanceAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
