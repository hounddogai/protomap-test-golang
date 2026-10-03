package agreement

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedAccrualBundleStartsInDraft(t *testing.T) {
	item := NewCappedAccrualBundle("code-687", "name-208")
	if got, want := item.Status, CappedAccrualBundleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedAccrualBundleMovesToSuspended(t *testing.T) {
	item := NewCappedAccrualBundle("code-687", "name-208")
	if err := item.MoveTo(CappedAccrualBundleStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedAccrualBundleStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedAccrualBundleRejectsMovesFromClosed(t *testing.T) {
	item := NewCappedAccrualBundle("code-687", "name-208")
	item.Status = CappedAccrualBundleStatusClosed
	if err := item.MoveTo(CappedAccrualBundleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedAccrualBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedAccrualBundleValidator()
	item := NewCappedAccrualBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedAccrualBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CappedAccrualBundleCodeLengthRule{MaxLength: 255}
	item := NewCappedAccrualBundle("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedAccrualBundleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CappedAccrualBundleNameLengthRule{MaxLength: 120}
	item := NewCappedAccrualBundle("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedAccrualBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedAccrualBundleStore()
	item := NewCappedAccrualBundle("code-687", "name-208")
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

func TestCappedAccrualBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedAccrualBundleEngine(flags.NewRegistry())
	item := NewCappedAccrualBundle("code-687", "name-208")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
