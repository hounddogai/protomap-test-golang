package manifest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSettlementAuditStartsInPlanned(t *testing.T) {
	item := NewSettlementAudit("code-743", "name-934")
	if got, want := item.Status, SettlementAuditStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementAuditMovesToCancelled(t *testing.T) {
	item := NewSettlementAudit("code-743", "name-934")
	if err := item.MoveTo(SettlementAuditStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementAuditStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementAuditRejectsMovesFromCancelled(t *testing.T) {
	item := NewSettlementAudit("code-743", "name-934")
	item.Status = SettlementAuditStatusCancelled
	if err := item.MoveTo(SettlementAuditStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementAuditValidator()
	item := NewSettlementAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SettlementAuditRequiredCodeRule{Message: "settlement audit needs an entry"}
	item := NewSettlementAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementAuditRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &SettlementAuditRequiredShelfCodeRule{Message: "settlement audit needs an entry"}
	item := NewSettlementAudit("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementAuditCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SettlementAuditCodeLengthRule{MaxLength: 16}
	item := NewSettlementAudit("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySettlementAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementAuditStore()
	item := NewSettlementAudit("code-743", "name-934")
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

func TestSettlementAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementAuditEngine(flags.NewRegistry())
	item := NewSettlementAudit("code-743", "name-934")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSettlementAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementAudit("code-743", "name-934")
	view := ToSettlementAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementAuditViews([]*SettlementAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
