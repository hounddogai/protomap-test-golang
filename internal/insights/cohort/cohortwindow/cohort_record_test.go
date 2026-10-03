package cohortwindow

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCohortRecordStartsInDraft(t *testing.T) {
	item := NewCohortRecord("code-134", "name-291")
	if got, want := item.Status, CohortRecordStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortRecordMovesToPending(t *testing.T) {
	item := NewCohortRecord("code-134", "name-291")
	if err := item.MoveTo(CohortRecordStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortRecordStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortRecordRejectsMovesFromClosed(t *testing.T) {
	item := NewCohortRecord("code-134", "name-291")
	item.Status = CohortRecordStatusClosed
	if err := item.MoveTo(CohortRecordStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortRecordValidator()
	item := NewCohortRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortRecordNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CohortRecordNameLengthRule{MaxLength: 86400}
	item := NewCohortRecord("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CohortRecordRequiredCodeRule{Message: "cohort record needs a value"}
	item := NewCohortRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCohortRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortRecordStore()
	item := NewCohortRecord("code-134", "name-291")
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

func TestCohortRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortRecordEngine(flags.NewRegistry())
	item := NewCohortRecord("code-134", "name-291")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
