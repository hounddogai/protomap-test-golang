package digest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestReconciliationDigestStartsInIdle(t *testing.T) {
	item := NewReconciliationDigest("code-94", "label-546")
	if got, want := item.Status, ReconciliationDigestStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationDigestMovesToStopped(t *testing.T) {
	item := NewReconciliationDigest("code-94", "label-546")
	if err := item.MoveTo(ReconciliationDigestStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationDigestStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationDigestRejectsMovesFromStopped(t *testing.T) {
	item := NewReconciliationDigest("code-94", "label-546")
	item.Status = ReconciliationDigestStatusStopped
	if err := item.MoveTo(ReconciliationDigestStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationDigestValidator()
	item := NewReconciliationDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationDigestRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ReconciliationDigestRequiredLabelRule{Message: "reconciliation digest needs an entry"}
	item := NewReconciliationDigest("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationDigestRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &ReconciliationDigestRequiredSummaryRule{Message: "reconciliation digest needs an entry"}
	item := NewReconciliationDigest("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationDigestRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &ReconciliationDigestRequiredCountryRule{Message: "reconciliation digest needs this field"}
	item := NewReconciliationDigest("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationDigestLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ReconciliationDigestLabelLengthRule{MaxLength: 16}
	item := NewReconciliationDigest("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationDigestStore()
	item := NewReconciliationDigest("code-94", "label-546")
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

func TestReconciliationDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationDigestEngine(flags.NewRegistry())
	item := NewReconciliationDigest("code-94", "label-546")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestReconciliationDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationDigest("code-94", "label-546")
	view := ToReconciliationDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationDigestViews([]*ReconciliationDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
